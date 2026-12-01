// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { computed, effect, inject, Service, signal, untracked } from '@angular/core';
import { ApiClient } from '../core/api-client.service';
import { ModelInfo, ModelRef, ModelsResponse, VaultStats } from '../core/api.types';
import { BackendService } from '../core/backend.service';
import { AppSettings, EMPTY_SETTINGS, SettingsService } from '../core/settings.service';
import { checkSelection, contextBudget, sameModel } from './model-options';

/** Folders (vault-relative, globs allowed) and tags a question is restricted to. */
export interface ScopeFilter {
  paths: string[];
  tags: string[];
}

const EMPTY_SCOPE: ScopeFilter = { paths: [], tags: [] };

/**
 * Keeps the selected vault and models, persists them, and restarts the backend when the vault,
 * the embedding model or the .env file change. The answer model is sent with every question,
 * so changing it needs no restart.
 */
@Service()
export class WorkspaceService {
  private readonly backend = inject(BackendService);
  private readonly settingsStore = inject(SettingsService);
  private readonly api = inject(ApiClient);

  private readonly _settings = signal<AppSettings>(EMPTY_SETTINGS);
  private readonly _models = signal<ModelInfo[]>([]);
  private readonly _active = signal<ModelsResponse['active'] | null>(null);
  private readonly _modelsError = signal<string | null>(null);
  private readonly _localError = signal<string | null>(null);
  private readonly _refreshing = signal(false);
  private readonly _answerNotice = signal<string | null>(null);
  private readonly _answerBlocked = signal(false);
  private readonly _embeddingNotice = signal<string | null>(null);
  private readonly _stats = signal<VaultStats | null>(null);
  /** Selected answer mode per vault; kept until the app closes. */
  private readonly _modes = signal<Readonly<Record<string, string>>>({});
  /** Retrieval scope filter per vault; kept until the app closes. */
  private readonly _scopes = signal<Readonly<Record<string, ScopeFilter>>>({});
  /** Cloud providers the user agreed to send vault excerpts to; kept until the app closes. */
  private readonly _cloudConsent = signal<ReadonlySet<string>>(new Set());

  readonly settings = this._settings.asReadonly();
  /** Last successfully loaded model list; kept while the backend restarts. */
  readonly models = this._models.asReadonly();
  readonly modelsError = this._modelsError.asReadonly();
  /** Why the local Ollama daemon could not list its models; cloud models stay available. */
  readonly localError = this._localError.asReadonly();
  readonly refreshing = this._refreshing.asReadonly();
  /** Persistent notice about a missing answer model; cleared when the user selects one. */
  readonly answerNotice = this._answerNotice.asReadonly();
  /** No answer model is available; asking is disabled until the user selects one. */
  readonly answerBlocked = this._answerBlocked.asReadonly();
  /** Persistent notice about a missing embedding model; the setting itself is never changed. */
  readonly embeddingNotice = this._embeddingNotice.asReadonly();
  readonly stats = this._stats.asReadonly();
  readonly cloudConsent = this._cloudConsent.asReadonly();
  /** Mode preset id selected for the current vault; '' answers without a mode. */
  readonly selectedMode = computed(() => this._modes()[this._settings().vault ?? ''] ?? '');
  /** Folder and tag filter of the current vault; empty lists search the whole vault. */
  readonly scopeFilter = computed<ScopeFilter>(
    () => this._scopes()[this._settings().vault ?? ''] ?? EMPTY_SCOPE,
  );
  readonly status = this.backend.status;
  readonly version = this.backend.version;
  readonly systemInfo = this.backend.systemInfo;
  /**
   * Context budget of the selected answer model: computed from host and model unless fixed in
   * ai.yaml; sent with every question when it is automatic.
   */
  readonly contextBudget = computed(() => {
    const active = this._active();
    const ref =
      this._settings().answerModel ?? (active ? { provider: 'ollama', name: active.model } : null);
    const model = ref
      ? this._models().find(
          (m) => (m.provider ?? 'ollama') === ref.provider && sameModel(m.name, ref.name),
        )
      : undefined;
    return contextBudget(model, this.systemInfo(), active);
  });
  readonly ready = computed(() => this.status().state === 'ready');
  readonly unindexed = computed(() => this.status().state === 'unindexed');
  readonly canListModels = computed(() => this.backend.apiBaseUrl() !== null);

  constructor() {
    effect(() => {
      if (this.backend.apiBaseUrl()) {
        // Only the backend URL triggers a reload, not the signals refreshModels() reads.
        untracked(() => void this.refreshModels());
      }
      if (this.ready()) {
        untracked(() => void this.refreshStats());
      } else {
        this._stats.set(null);
      }
    });
  }

  /** Restores saved settings and starts md-api (for model discovery or existing vault index) unless already running. */
  async init(): Promise<void> {
    await this.backend.init();
    const saved = await this.settingsStore.load();
    this._settings.set(saved);
    if (this.status().state === 'idle' && !this.status().apiBaseUrl) {
      await this.backend.applyConfig(this.backendConfig(saved));
    }
  }

  selectVault(vault: string): Promise<void> {
    return this.update({ vault }, false);
  }

  /** Persists the answer model; no restart, it is sent with every question. */
  /** Remembers the answer mode for the current vault until the app closes. */
  selectMode(id: string): void {
    const vault = this._settings().vault ?? '';
    this._modes.update((modes) => ({ ...modes, [vault]: id }));
  }

  /** Adds a folder (or glob) or a tag to the scope filter of the current vault; duplicates are ignored. */
  addScope(kind: keyof ScopeFilter, value: string): void {
    const v = kind === 'tags' ? value.trim().replace(/^#/, '') : value.trim();
    if (!v) {
      return;
    }
    this.updateScope((f) =>
      f[kind].some((x) => x.toLowerCase() === v.toLowerCase())
        ? f
        : { ...f, [kind]: [...f[kind], v] },
    );
  }

  removeScope(kind: keyof ScopeFilter, value: string): void {
    this.updateScope((f) => ({ ...f, [kind]: f[kind].filter((x) => x !== value) }));
  }

  clearScope(): void {
    this.updateScope(() => EMPTY_SCOPE);
  }

  private updateScope(fn: (f: ScopeFilter) => ScopeFilter): void {
    const vault = this._settings().vault ?? '';
    this._scopes.update((all) => ({ ...all, [vault]: fn(all[vault] ?? EMPTY_SCOPE) }));
  }

  async selectAnswerModel(answerModel: ModelRef): Promise<void> {
    const next = { ...this._settings(), answerModel };
    this._settings.set(next);
    this._answerNotice.set(null);
    this._answerBlocked.set(false);
    await this.settingsStore.save(next);
  }

  /**
   * Persists the embedding model. If a vault is already indexed (`ready`), triggers re-indexing
   * so missing embeddings for the new model are computed; if no vault is indexed yet (`unindexed`
   * or `idle`), only saves the setting until the user explicitly clicks "Vault indexieren".
   */
  selectEmbeddingModel(embeddingModel: string | null): Promise<void> {
    this._embeddingNotice.set(null);
    const shouldReindex = this.status().state === 'ready' && Boolean(this._settings().vault);
    return this.update({ embeddingModel }, shouldReindex);
  }

  selectEnvFile(envFile: string | null): Promise<void> {
    return this.update({ envFile }, false);
  }

  /** Explicitly runs `md-indexer` for the currently selected vault and embedding model. */
  async indexVault(): Promise<void> {
    const current = this._settings();
    if (!current.vault) {
      return;
    }
    await this.backend.indexVault({
      vault: current.vault,
      embeddingModel: current.embeddingModel,
      envFile: current.envFile,
    });
  }

  /** Records that vault excerpts may be sent to `provider` until the app closes. */
  grantCloudConsent(provider: string): void {
    this._cloudConsent.update((granted) => new Set(granted).add(provider));
  }

  /** Opens a GitHub release page in the system default browser. */
  openRelease(url: string): Promise<void> {
    return this.backend.openRelease(url);
  }

  private async update(patch: Partial<AppSettings>, runIndexer: boolean): Promise<void> {
    const next = { ...this._settings(), ...patch };
    this._settings.set(next);
    await this.settingsStore.save(next);
    if (runIndexer && next.vault) {
      await this.backend.indexVault({
        vault: next.vault,
        embeddingModel: next.embeddingModel,
        envFile: next.envFile,
      });
    } else {
      await this.backend.applyConfig(this.backendConfig(next));
    }
  }

  private backendConfig(settings: AppSettings) {
    return {
      vault: settings.vault,
      embeddingModel: settings.embeddingModel,
      envFile: settings.envFile,
    };
  }

  /** Loads vault statistics when the vault is indexed (`ready`). */
  async refreshStats(): Promise<void> {
    if (!this.ready()) {
      return;
    }
    try {
      this._stats.set(await this.api.vaultStats());
    } catch {
      // Optional UI summary; ignore if the endpoint is unavailable.
    }
  }

  /**
   * Reloads the model list without restarting the backend and checks the saved models against it.
   * The previous list stays visible while loading and when loading fails.
   */
  async refreshModels(): Promise<void> {
    if (this._refreshing()) {
      return;
    }
    this._refreshing.set(true);
    try {
      const response = await this.api.listModels();
      this._models.set(response.models);
      this._active.set(response.active ?? null);
      this._modelsError.set(null);
      this._localError.set(response.local_error ?? null);
      const current = this._settings();
      const check = checkSelection(current, response);
      this._answerNotice.set(check.answerNotice);
      this._answerBlocked.set(check.answerBlocked);
      this._embeddingNotice.set(check.embeddingNotice);
      if (check.answerModel !== current.answerModel) {
        const next: AppSettings = { ...current, answerModel: check.answerModel };
        this._settings.set(next);
        await this.settingsStore.save(next);
      }
    } catch (err) {
      this._modelsError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this._refreshing.set(false);
    }
  }
}
