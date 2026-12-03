// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { inject, InjectionToken, Service } from '@angular/core';
import { fetch as tauriFetch } from '@tauri-apps/plugin-http';
import {
  Answer,
  AnswerRating,
  ApiEnvelope,
  DocumentView,
  FolderList,
  GapReport,
  ModelRef,
  ModelsResponse,
  ModelTestResult,
  PromptCollection,
  PromptPreset,
  ProviderErrorKind,
  RetrievalScope,
  SearchResult,
  TagList,
  VaultStats,
} from './api.types';
import { BackendService } from './backend.service';

/** md-api error; `kind` classifies failures of the selected LLM provider. */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly kind?: ProviderErrorKind,
    /** HTTP status of the response. */
    readonly status?: number,
  ) {
    super(message);
  }
}

/** Transport used by ApiClient; tests provide a stub instead of module-mocking the Tauri plugin. */
export const HTTP_FETCH = new InjectionToken<typeof tauriFetch>('HTTP_FETCH', {
  providedIn: 'root',
  factory: () => tauriFetch,
});

/**
 * HTTP client for md-api. Requests go through the Tauri HTTP plugin, which is scoped to
 * 127.0.0.1 and avoids CORS preflights that md-api does not answer.
 */
@Service()
export class ApiClient {
  private readonly backend = inject(BackendService);
  private readonly fetch = inject(HTTP_FETCH);

  listModels(): Promise<ModelsResponse> {
    return this.request<ModelsResponse>('/api/ai/models');
  }

  /** Vault folders with documents, relative to the vault, for the scope filter. */
  listFolders(): Promise<FolderList> {
    return this.request<FolderList>('/api/folders');
  }

  /** Tags of at least two documents, most used first, for the scope filter. */
  listTags(): Promise<TagList> {
    return this.request<TagList>('/api/tags');
  }

  /** Modes and question templates of the prompt collection; md-api re-reads the file per call. */
  listPrompts(): Promise<PromptCollection> {
    return this.request<PromptCollection>('/api/ai/prompts');
  }

  /** Knowledge gaps of the whole vault, found in the index without an LLM. */
  gapReport(): Promise<GapReport> {
    return this.request<GapReport>('/api/ai/gaps/report');
  }

  /** Stores the rating of an answer locally and returns its id. */
  rateAnswer(rating: AnswerRating): Promise<{ id: string }> {
    return this.request<{ id: string }>('/api/ai/feedback', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(rating),
    });
  }

  /** Appends a question template to the prompt collection; status 409 when the id is taken. */
  addTemplate(template: { id: string; label: string; template: string }): Promise<PromptPreset> {
    return this.request<PromptPreset>('/api/ai/prompts', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(template),
    });
  }

  /** Asks a question; without `model` md-api answers with its default local model. */
  ask(
    question: string,
    model?: ModelRef | null,
    options?: {
      signal?: AbortSignal;
      onToken?: (token: string) => void;
      onReset?: () => void;
      /** Context budget for local models; md-api ignores it for cloud models or a fixed ai.yaml value. */
      maxContextTokens?: number;
      /** Mode preset (see listPrompts) to answer in. */
      modeId?: string;
      /** Restricts retrieval to these folders/tags; omitted when empty. */
      scope?: RetrievalScope;
    },
  ): Promise<Answer> {
    const body = JSON.stringify({
      question,
      ...(model ? { model } : {}),
      ...(options?.maxContextTokens ? { max_context_tokens: options.maxContextTokens } : {}),
      ...(options?.modeId ? { mode_id: options.modeId } : {}),
      ...(hasScope(options?.scope) ? { scope: options!.scope } : {}),
    });
    if (options?.onToken) {
      return this.askStream(
        body,
        { onToken: options.onToken, onReset: options.onReset },
        options.signal,
      );
    }
    return this.request<Answer>('/api/ai/ask', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body,
      signal: options?.signal,
    });
  }

  private async askStream(
    body: string,
    handlers: StreamHandlers,
    signal?: AbortSignal,
  ): Promise<Answer> {
    const baseUrl = this.backend.apiBaseUrl();
    if (!baseUrl) {
      throw new Error('Backend ist nicht bereit.');
    }
    const response = await this.fetch(`${baseUrl}/api/ai/ask/stream`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body,
      signal,
    });
    if (!response.ok) {
      let body: ApiEnvelope<Answer> | undefined;
      try {
        body = (await response.json()) as ApiEnvelope<Answer>;
      } catch {
        // non-JSON error body
      }
      throw new ApiError(
        body?.error ?? `md-api antwortete mit HTTP ${response.status}.`,
        body?.error_kind,
      );
    }
    if (response.body) {
      return readSseStream(response.body, handlers);
    }
    return parseSseBuffer(await response.text(), handlers);
  }

  /** Tests connectivity, API key validity and latency of the selected answer model without vault context. */
  testModel(model?: ModelRef | null): Promise<ModelTestResult> {
    return this.request<ModelTestResult>('/api/ai/models/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(model ? { model } : {}),
    });
  }

  /** Loads an indexed document by its exact path. */
  documentByPath(path: string): Promise<DocumentView> {
    return this.request<DocumentView>(`/api/document?${new URLSearchParams({ path })}`);
  }

  /** Resolves an indexed document by title relative to `from`. */
  documentByTitle(title: string, from = ''): Promise<DocumentView> {
    return this.request<DocumentView>(`/api/document?${new URLSearchParams({ title, from })}`);
  }

  /** Searches indexed notes via SQLite FTS5 BM25 ranking. */
  search(query: string): Promise<SearchResult[]> {
    return this.request<{ results: SearchResult[] | null }>(
      `/api/search?${new URLSearchParams({ q: query })}`,
    ).then((r) => r.results ?? []);
  }

  /** Returns the titles of documents linking to `title`. */
  backlinks(title: string): Promise<string[]> {
    return this.request<string[] | null>(`/api/backlinks/${encodeURIComponent(title)}`).then(
      (b) => b ?? [],
    );
  }

  /** Returns counts of indexed notes, sections, entities, links and section embeddings. */
  vaultStats(): Promise<VaultStats> {
    return this.request<VaultStats>('/api/stats');
  }

  private async request<T>(path: string, init?: RequestInit): Promise<T> {
    const baseUrl = this.backend.apiBaseUrl();
    if (!baseUrl) {
      throw new Error('Backend ist nicht bereit.');
    }
    const response = await this.fetch(baseUrl + path, init);
    let body: ApiEnvelope<T>;
    try {
      body = (await response.json()) as ApiEnvelope<T>;
    } catch {
      throw new ApiError(`md-api antwortete mit HTTP ${response.status}.`);
    }
    if (!response.ok || !body.success || body.data === undefined) {
      throw new ApiError(
        body.error ?? `md-api antwortete mit HTTP ${response.status}.`,
        body.error_kind,
        response.status,
      );
    }
    return body.data;
  }
}

/** Callbacks for streamed answers. */
interface StreamHandlers {
  onToken: (token: string) => void;
  /** The tokens received so far were model reasoning; discard them. */
  onReset?: () => void;
}

interface SseEvent {
  type: 'token' | 'reset' | 'done' | 'error';
  token?: string;
  answer?: Answer;
  error?: string;
  error_kind?: ProviderErrorKind;
}

async function readSseStream(
  stream: ReadableStream<Uint8Array>,
  handlers: StreamHandlers,
): Promise<Answer> {
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let finalAnswer: Answer | null = null;

  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) {
        break;
      }
      buffer += decoder.decode(value, { stream: true });
      let idx: number;
      while ((idx = buffer.indexOf('\n\n')) !== -1) {
        const frame = buffer.slice(0, idx);
        buffer = buffer.slice(idx + 2);
        const ans = handleSseFrame(frame, handlers);
        if (ans) {
          finalAnswer = ans;
        }
      }
    }
    if (buffer.trim()) {
      const ans = handleSseFrame(buffer, handlers);
      if (ans) {
        finalAnswer = ans;
      }
    }
  } finally {
    reader.releaseLock();
  }
  if (!finalAnswer) {
    throw new ApiError('Stream ohne vollständige Antwort beendet.');
  }
  return finalAnswer;
}

function parseSseBuffer(buffer: string, handlers: StreamHandlers): Answer {
  let finalAnswer: Answer | null = null;
  for (const frame of buffer.split('\n\n')) {
    if (frame.trim()) {
      const ans = handleSseFrame(frame, handlers);
      if (ans) {
        finalAnswer = ans;
      }
    }
  }
  if (!finalAnswer) {
    throw new ApiError('Stream ohne vollständige Antwort beendet.');
  }
  return finalAnswer;
}

function handleSseFrame(frame: string, handlers: StreamHandlers): Answer | null {
  for (const line of frame.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed.startsWith('data:')) {
      continue;
    }
    const ev = JSON.parse(trimmed.slice(5).trim()) as SseEvent;
    if (ev.type === 'token' && ev.token) {
      handlers.onToken(ev.token);
    } else if (ev.type === 'reset') {
      handlers.onReset?.();
    } else if (ev.type === 'error') {
      throw new ApiError(ev.error ?? 'Anfrage fehlgeschlagen.', ev.error_kind);
    } else if (ev.type === 'done' && ev.answer) {
      return ev.answer;
    }
  }
  return null;
}

function hasScope(scope: RetrievalScope | undefined): boolean {
  return (scope?.paths?.length ?? 0) > 0 || (scope?.tags?.length ?? 0) > 0;
}
