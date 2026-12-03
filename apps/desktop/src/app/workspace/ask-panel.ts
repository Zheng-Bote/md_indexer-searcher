// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import {
  Component,
  computed,
  DestroyRef,
  DOCUMENT,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { HlmAlertImports } from '@spartan-ng/helm/alert';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmSpinnerImports } from '@spartan-ng/helm/spinner';
import { HlmTextareaImports } from '@spartan-ng/helm/textarea';
import { toast } from '@spartan-ng/brain/sonner';
import { marked } from 'marked';
import { ApiClient, ApiError } from '../core/api-client.service';
import { Answer, ProviderErrorKind, SourceCitation } from '../core/api.types';
import { AnswerExport, ExportMeta } from './answer-export';
import { AnswerFeedback } from './answer-feedback';
import { AnswerView, formatDuration } from './answer-view';
import { DocumentViewer, SourceRef } from './document-viewer';
import { PromptBar } from './prompt-bar';
import { SaveTemplate } from './save-template';
import { ScopeFilterBar } from './scope-filter';
import { ContextBudget, providerLabel } from './model-options';
import { WorkspaceService } from './workspace.service';

@Component({
  selector: 'app-ask-panel',
  imports: [
    HlmAlertImports,
    HlmButtonImports,
    HlmSpinnerImports,
    HlmTextareaImports,
    AnswerExport,
    AnswerFeedback,
    AnswerView,
    DocumentViewer,
    PromptBar,
    SaveTemplate,
    ScopeFilterBar,
  ],
  template: `
    <form class="flex flex-col gap-2" (submit)="submit($event)">
      <label class="text-sm font-medium" for="question">Frage an den Vault</label>
      <app-prompt-bar [disabled]="busy()" (templateApplied)="applyTemplate($event)" />
      <app-scope-filter [disabled]="busy()" />
      <textarea
        hlmTextarea
        id="question"
        rows="3"
        placeholder="z. B. Wie funktioniert die Ingestion Pipeline?"
        [value]="question()"
        [disabled]="busy()"
        (input)="onInput($event)"
        (keydown.control.enter)="submit($event)"
      ></textarea>
      <div class="flex items-center justify-between gap-2">
        @if (answerBlocked()) {
          <span class="text-destructive text-xs">Kein Antwort-Modell verfügbar – bitte links ein Modell wählen.</span>
        } @else {
          <span class="text-muted-foreground text-xs">Strg+Enter zum Senden</span>
        }
        <div class="flex items-center gap-2">
          <button
            hlmBtn
            variant="ghost"
            type="button"
            [disabled]="!templateQuestion()"
            (click)="savingTemplate.set(true)"
          >
            Als Vorlage speichern
          </button>
          @if (busy()) {
            <button
              hlmBtn
              variant="outline"
              type="button"
              data-testid="cancel-ask"
              (click)="cancel()"
            >
              Abbrechen
            </button>
          }
          <button hlmBtn type="submit" [disabled]="!canAsk()">
            @if (busy()) {
              <hlm-spinner aria-hidden="true" />
              Antwort wird erzeugt… {{ elapsedLabel() }}
            } @else {
              Fragen
            }
          </button>
        </div>
      </div>
    </form>

    @if (pendingConsent(); as provider) {
      <div
        hlmAlert
        role="alertdialog"
        aria-labelledby="consent-title"
        aria-describedby="consent-text"
        class="mt-4"
      >
        <h3 hlmAlertTitle id="consent-title">Frage an {{ provider }} senden?</h3>
        <p hlmAlertDescription id="consent-text">
          Für die Antwort werden Auszüge aus deinem Vault an {{ provider }} übertragen. Die
          Zustimmung gilt, bis die App geschlossen wird.
        </p>
        <div class="mt-3 flex gap-2">
          <button hlmBtn size="sm" type="button" (click)="confirmCloud()">Senden</button>
          <button
            hlmBtn
            variant="outline"
            size="sm"
            type="button"
            (click)="pendingConsent.set(null)"
          >
            Abbrechen
          </button>
        </div>
      </div>
    }

    <div class="mt-6 flex flex-col gap-4" aria-live="polite">
      @if (busy() && !cloudProvider()) {
        <p class="text-muted-foreground text-sm">
          Auf CPU kann die Antwort mehrere Minuten dauern.
        </p>
      }
      @if (error(); as message) {
        <div hlmAlert variant="destructive" role="alert">
          <h3 hlmAlertTitle>Frage fehlgeschlagen</h3>
          <p hlmAlertDescription>{{ message }}</p>
        </div>
      }
      @if (streamingText() && (busy() || !answer())) {
        <div class="rounded-lg border p-4" data-testid="streaming-preview">
          <div class="answer-markdown" [innerHTML]="streamingHtml()"></div>
        </div>
      }
      @if (answer(); as result) {
        <app-answer-view
          [answer]="result"
          [durationMs]="durationMs()"
          (sourceSelected)="openSource($event)"
        />
        @if (exportMeta(); as meta) {
          <app-answer-feedback [answer]="result" [meta]="meta" />
          <app-answer-export [answer]="result" [meta]="meta" />
        }
      }
    </div>

    <!-- The answer stays rendered underneath, so closing the viewer keeps its state and scroll position. -->
    @if (openedSource(); as source) {
      <app-document-viewer [source]="source" (closed)="closeSource()" />
    }
    @if (savingTemplate()) {
      <app-save-template
        [question]="templateQuestion()"
        (saved)="templateSaved()"
        (closed)="savingTemplate.set(false)"
      />
    }
  `,
})
export class AskPanel {
  private readonly api = inject(ApiClient);
  private readonly workspace = inject(WorkspaceService);
  private readonly document = inject(DOCUMENT);

  protected readonly question = signal('');
  protected readonly busy = signal(false);
  protected readonly streamingText = signal('');
  protected readonly streamingHtml = computed(() =>
    marked.parse(this.streamingText(), { async: false }),
  );
  protected readonly answer = signal<Answer | null>(null);
  protected readonly error = signal<string | null>(null);
  /** Time of the last completed request, shown with its answer. */
  protected readonly durationMs = signal<number | null>(null);
  /** Vault and mode the current answer was asked with, for its export. */
  protected readonly exportMeta = signal<ExportMeta | null>(null);
  protected readonly openedSource = signal<SourceRef | null>(null);
  private readonly promptBar = viewChild.required(PromptBar);
  protected readonly savingTemplate = signal(false);
  /** The current question or, if the field is empty, the last answered one. */
  protected readonly templateQuestion = computed(
    () => this.question().trim() || (this.answer()?.question ?? ''),
  );
  /** Element that opened the viewer; focus returns to it on close. */
  private opener: HTMLElement | null = null;
  private abortController: AbortController | null = null;
  private readonly elapsedMs = signal(0);
  protected readonly elapsedLabel = computed(() => formatDuration(this.elapsedMs()));
  protected readonly answerBlocked = this.workspace.answerBlocked;
  private timer: ReturnType<typeof setInterval> | undefined;
  protected readonly canAsk = computed(
    () =>
      this.workspace.ready() &&
      !this.workspace.answerBlocked() &&
      !this.busy() &&
      this.question().trim().length > 0,
  );
  /** Display name of the selected answer model's provider if that model runs in the cloud. */
  protected readonly cloudProvider = computed(() => {
    const ref = this.workspace.settings().answerModel;
    if (!ref) {
      return null;
    }
    const info = this.workspace
      .models()
      .find((m) => (m.provider ?? 'ollama') === ref.provider && m.name === ref.name);
    return info?.locality === 'cloud' ? providerLabel(ref.provider, ref.name) : null;
  });
  /** Provider waiting for the user's consent before the question is sent. */
  protected readonly pendingConsent = signal<string | null>(null);

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      clearInterval(this.timer);
      this.abortController?.abort();
    });
  }

  protected cancel(): void {
    this.abortController?.abort();
  }

  protected openSource(source: SourceCitation): void {
    this.opener = this.document.activeElement as HTMLElement | null;
    this.openedSource.set({ path: source.path, section: source.section });
  }

  protected closeSource(): void {
    this.openedSource.set(null);
    this.opener?.focus();
    this.opener = null;
  }

  /** Puts a completed question template into the question field for review before sending. */
  protected applyTemplate(text: string): void {
    this.question.set(text);
    this.document.getElementById('question')?.focus();
  }

  protected templateSaved(): void {
    this.savingTemplate.set(false);
    this.promptBar().reload();
    toast.success('Vorlage gespeichert');
  }

  protected onInput(event: Event): void {
    this.question.set((event.target as HTMLTextAreaElement).value);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.canAsk()) {
      return;
    }
    const cloud = this.cloudProvider();
    if (cloud && !this.workspace.cloudConsent().has(cloud)) {
      this.pendingConsent.set(cloud);
      return;
    }
    await this.send();
  }

  protected async confirmCloud(): Promise<void> {
    const provider = this.pendingConsent();
    if (!provider) {
      return;
    }
    this.workspace.grantCloudConsent(provider);
    this.pendingConsent.set(null);
    await this.send();
  }

  private async send(): Promise<void> {
    this.abortController?.abort();
    const controller = new AbortController();
    this.abortController = controller;
    this.busy.set(true);
    this.streamingText.set('');
    this.error.set(null);
    this.answer.set(null);
    this.durationMs.set(null);
    const startedAt = performance.now();
    const vault = this.workspace.settings().vault;
    const mode = this.workspace.selectedMode();
    this.elapsedMs.set(0);
    this.timer = setInterval(() => this.elapsedMs.set(performance.now() - startedAt), 1000);
    try {
      const answer = await this.api.ask(
        this.question().trim(),
        this.workspace.settings().answerModel,
        {
          signal: controller.signal,
          onToken: (token: string) => this.streamingText.update((prev) => prev + token),
          onReset: () => this.streamingText.set(''),
          maxContextTokens: automaticBudget(this.workspace.contextBudget()),
          modeId: mode || undefined,
          scope: this.workspace.scopeFilter(),
        },
      );
      if (controller.signal.aborted) {
        this.streamingText.set('');
        return;
      }
      this.durationMs.set(performance.now() - startedAt);
      this.exportMeta.set({ date: new Date(), vault, mode });
      this.answer.set(answer);
      this.streamingText.set('');
      // The answering model is now loaded; update the selector's "geladen" marks.
      void this.workspace.refreshModels();
    } catch (err) {
      if (controller.signal.aborted || (err instanceof Error && err.name === 'AbortError')) {
        this.streamingText.set('');
        return;
      }
      this.error.set(
        `${describeError(err)} (nach ${formatDuration(performance.now() - startedAt)} min)`,
      );
    } finally {
      clearInterval(this.timer);
      if (this.abortController === controller) {
        this.abortController = null;
        this.busy.set(false);
      }
    }
  }
}

const ERROR_LABELS: Record<ProviderErrorKind, string> = {
  auth: 'API-Key ungültig oder ohne Berechtigung',
  rate_limit: 'Rate-Limit erreicht, bitte später erneut versuchen',
  refusal: 'Anfrage vom Modell abgelehnt',
  truncated: 'Antwort abgeschnitten (Ausgabelimit erreicht)',
  timeout: 'Zeitüberschreitung',
  unavailable: 'Anbieter nicht erreichbar',
};

/** Turns provider failures into a specific message; the raw md-api error stays as detail. */
/** The budget to send with a question: only an automatic one; md-api keeps fixed or cloud budgets. */
export function automaticBudget(budget: ContextBudget | null): number | undefined {
  return budget?.source === 'auto' ? budget.tokens : undefined;
}

export function describeError(err: unknown): string {
  const message = err instanceof Error ? err.message : String(err);
  if (err instanceof ApiError && err.kind) {
    return `${ERROR_LABELS[err.kind]}: ${message}`;
  }
  return message;
}
