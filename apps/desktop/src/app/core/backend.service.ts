// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { computed, Service, signal } from '@angular/core';
import { invoke } from '@tauri-apps/api/core';
import { listen } from '@tauri-apps/api/event';

export type BackendState = 'idle' | 'unindexed' | 'indexing' | 'starting' | 'ready' | 'error';

export interface IndexProgress {
  phase: 'files' | 'embeddings';
  done: number;
  total: number;
}

/** Mirrors the Rust `BackendStatus` emitted as `backend-status` event. */
export interface BackendStatus {
  state: BackendState;
  vault: string | null;
  apiBaseUrl: string | null;
  message: string | null;
  progress?: IndexProgress | null;
  logTail: string[];
}

export interface BackendConfig {
  vault: string | null;
  embeddingModel: string | null;
  /** Path of md_indexer's .env; md-api reads the cloud API keys from it. */
  envFile: string | null;
}

/** Application version and optional latest GitHub release information. */
export interface VersionStatus {
  current: string;
  latest: string | null;
  updateAvailable: boolean;
  releaseUrl: string | null;
}

/** Host hardware configuration used to recommend suitable local or cloud models. */
export interface SystemInfo {
  totalMemoryGb: number;
  cpuCores: number;
  arch: string;
  os: string;
}

/** Error of `saveMarkdownExport` when the target lies inside the vault and is not confirmed yet. */
export const INSIDE_VAULT = 'inside_vault';

const IDLE: BackendStatus = {
  state: 'idle',
  vault: null,
  apiBaseUrl: null,
  message: null,
  logTail: [],
};

/** Bridge to the Rust sidecar manager running md-indexer and md-api. */
@Service()
export class BackendService {
  private readonly _status = signal<BackendStatus>(IDLE);
  private readonly _version = signal<VersionStatus | null>(null);
  private readonly _systemInfo = signal<SystemInfo | null>(null);

  readonly status = this._status.asReadonly();
  readonly version = this._version.asReadonly();
  readonly systemInfo = this._systemInfo.asReadonly();
  /** Base URL of md-api, set whenever md-api is running (ready, unindexed or idle discovery mode). */
  readonly apiBaseUrl = computed(() => {
    const status = this._status();
    return status.state === 'ready' || status.state === 'unindexed' || status.state === 'idle'
      ? status.apiBaseUrl
      : null;
  });

  async init(): Promise<void> {
    void this.checkVersion();
    void this.loadSystemInfo();
    await listen<BackendStatus>('backend-status', (event) => this._status.set(event.payload));
    this._status.set(await invoke<BackendStatus>('backend_status'));
  }

  /** Starts or restarts md-api without running md-indexer first; progress arrives through status updates. */
  applyConfig(config: BackendConfig): Promise<void> {
    return invoke('apply_config', { ...config });
  }

  /** Runs md-indexer for the selected vault and then starts md-api. */
  indexVault(config: BackendConfig & { vault: string }): Promise<void> {
    return invoke('index_vault', { ...config });
  }

  /**
   * Opens a document's original source (absolute file path or http(s) URL) with the OS default application.
   * The Rust side re-checks the file type allowlist and never opens executables.
   */
  openSource(target: string): Promise<void> {
    return invoke('open_source', { target });
  }

  /**
   * Writes an exported answer to a Markdown file. Rejects with INSIDE_VAULT when `path` lies inside
   * `vault` and `allowInVault` is false.
   */
  saveMarkdownExport(
    path: string,
    content: string,
    vault: string | null,
    allowInVault: boolean,
  ): Promise<void> {
    return invoke('save_markdown_export', { path, content, vault, allowInVault });
  }

  /** Opens the GitHub release URL in the system default browser. */
  openRelease(url: string): Promise<void> {
    return invoke('open_release_url', { url });
  }

  private async checkVersion(): Promise<void> {
    try {
      this._version.set(await invoke<VersionStatus>('version_status'));
    } catch {
      // Version check is non-critical; ignore errors on startup.
    }
  }

  private async loadSystemInfo(): Promise<void> {
    try {
      this._systemInfo.set(await invoke<SystemInfo>('system_info'));
    } catch {
      // Hardware info is optional; ignore errors on startup.
    }
  }
}
