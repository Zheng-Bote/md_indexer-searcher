// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

/** Response envelope used by every md-api endpoint. */
export interface ApiEnvelope<T> {
  success: boolean;
  data?: T;
  error?: string;
  /** Set on provider failures of /api/ai/ask (HTTP 502). */
  error_kind?: ProviderErrorKind;
}

export type ProviderErrorKind =
  'auth' | 'rate_limit' | 'refusal' | 'truncated' | 'timeout' | 'unavailable';

export type Locality = 'local' | 'cloud';

export interface ModelInfo {
  name: string;
  size: number;
  family?: string;
  provider?: string;
  provider_name?: string;
  locality?: Locality;
  /** 'both' models can generate and embed and are offered in both selectors. */
  kind?: 'generation' | 'embedding' | 'both';
  parameter_size?: string;
  /** Local model currently held in memory by Ollama; answers without a cold start. */
  loaded?: boolean;
  /** Maximum context window of the model in tokens, if Ollama reports it. */
  context_length?: number;
  /** Mixture-of-experts models: experts per layer and experts active per token. */
  expert_count?: number;
  expert_used_count?: number;
}

/** Selects the model that answers a question. */
export interface ModelRef {
  provider: string;
  name: string;
}

/** Result of POST /api/ai/models/test. */
export interface ModelTestResult {
  model: string;
  provider: string;
  locality: Locality;
  duration_ms: number;
}

/** Display names of the provider IDs used by md-api. */
export const PROVIDER_NAMES: Record<string, string> = {
  ollama: 'Ollama',
  'ollama-cloud': 'Ollama Cloud',
  openrouter: 'OpenRouter',
  nvidia: 'NVIDIA NIM',
  claude: 'Claude',
  gemini: 'Gemini',
};

/**
 * Payload of GET /api/ai/models. An empty embedding_model means vectors are disabled; local_error is
 * set when the local Ollama daemon could not be reached and `models` holds only the cloud models.
 */
export interface ModelsResponse {
  models: ModelInfo[];
  active: {
    model: string;
    embedding_model: string;
    /** Local context budget of md-api; fixed when `max_context_tokens_configured` is set. */
    max_context_tokens?: number;
    max_context_tokens_configured?: boolean;
    cloud_max_context_tokens?: number;
    max_tokens?: number;
  };
  local_error?: string;
}

/**
 * Original file (PDF, EPUB, ...) or URL a Markdown document was converted from (frontmatter `source`).
 * md-api resolves relative paths against the document's folder and only checks the file's existence.
 */
export interface DocumentSource {
  raw: string;
  /** File name (or URL name) to display. */
  name: string;
  /** Resolved absolute local path; set for file sources. */
  path?: string;
  /** Set instead of `path` for http(s) sources. */
  url?: string;
  exists: boolean;
  /** May be opened with the OS default application (allowlisted file type or http(s) URL). */
  openable: boolean;
}

/**
 * How a source is grounded: `verified` = cited and delivered, `path_only` = cited, but the cited
 * section was not delivered, `context` = delivered but not cited by the model.
 */
export type CitationStatus = 'verified' | 'path_only' | 'context';

export interface SourceCitation {
  path: string;
  section?: string;
  snippet?: string;
  status?: CitationStatus;
  source?: DocumentSource;
}

/** Citation as written by the model. */
export interface CitationRef {
  path: string;
  section?: string;
}

/** How the model's citations match the delivered context; unverified ones are not in `sources`. */
export interface CitationCheck {
  verified: number;
  path_only: number;
  context: number;
  unverified?: CitationRef[] | null;
}

export interface KnowledgeGap {
  entity: string;
  reason: string;
}

/** Payload of POST /api/ai/ask. Go encodes empty slices as null. */
export interface Answer {
  question: string;
  answer: string;
  intent: string;
  model: string;
  provider?: string;
  locality?: Locality;
  sources: SourceCitation[] | null;
  gaps?: KnowledgeGap[] | null;
  /** Set for generated answers. */
  citation_check?: CitationCheck | null;
  /** Set for generated answers. */
  usage?: Usage | null;
  plan?: RetrievalPlan | null;
}

/** Restriction of retrieval to part of the vault: path globs and/or tags (either matches). */
export interface RetrievalScope {
  paths?: string[] | null;
  tags?: string[] | null;
}

/** Parts of the executed retrieval plan the app shows. */
export interface RetrievalPlan {
  /** Active scopes; a document must match all of them. */
  scope?: RetrievalScope[] | null;
  /** Number of documents inside the scope. */
  scope_documents?: number;
}

/** Token counts and context budget use of a generated answer. */
export interface Usage {
  prompt_tokens: number;
  output_tokens: number;
  /** Counts were estimated because the provider reported none. */
  estimated?: boolean;
  context_tokens: number;
  context_budget: number;
  context_truncated: boolean;
  dropped_blocks?: number;
  /** Only for cloud models with a configured price. */
  estimated_cost?: { amount: number; currency: string } | null;
}

/** Outgoing wikilink target that resolves to a document of the current vault. */
export interface ResolvedLink {
  target: string;
  path: string;
}

/** Payload of GET /api/document. */
export interface DocumentView {
  id: string;
  path: string;
  title: string;
  markdown: string;
  links: ResolvedLink[] | null;
  source?: DocumentSource;
}

/** One FTS5 search hit returned by GET /api/search?q=. */
export interface SearchResult {
  document_id: string;
  path: string;
  title: string;
  snippet: string;
  rank: number;
  source?: DocumentSource;
}

/** Payload of GET /api/stats. */
export interface VaultStats {
  documents: number;
  sections: number;
  entities: number;
  links: number;
  embedded_sections: number;
  embedding_model?: string;
}

/** One gap: a missing thing (`name`) with the documents mentioning it, or a document with a problem. */
export interface GapFinding {
  name?: string;
  note?: string;
  documents: { path: string; title: string }[];
  /** Number of affected documents; `documents` may list fewer. */
  document_count: number;
}

/** Findings of one kind; `total` also counts those not listed. */
export interface GapCategory {
  id: string;
  label: string;
  total: number;
  findings: GapFinding[];
}

/** Payload of GET /api/ai/gaps/report. */
export interface GapReport {
  documents: number;
  categories: GapCategory[];
}

/** Rating of an answer for POST /api/ai/feedback; with the `id` of an earlier rating it replaces that one. */
export interface AnswerRating {
  id?: string;
  rating: 'up' | 'down';
  comment: string;
  question: string;
  answer: string;
  intent: string;
  model: string;
  provider?: string;
  mode_id: string;
  /** Cited documents only. */
  sources: CitationRef[];
}

/** Payload of GET /api/folders. */
export interface FolderList {
  folders: { path: string; documents: number }[] | null;
}

/** Payload of GET /api/tags. */
export interface TagList {
  tags: { name: string; documents: number }[] | null;
}

/** Entry of the prompt collection (GET /api/ai/prompts). */
export interface PromptPreset {
  id: string;
  label: string;
  description?: string;
  /** mode: appended to the system prompt; template: question with {{placeholders}}. */
  kind: 'mode' | 'template';
  template?: string;
  vars?: string[] | null;
  /** Modes only: retrieval is restricted to this scope while the mode is active. */
  scope?: RetrievalScope | null;
  source: string;
}

/** Payload of GET /api/ai/prompts. Go encodes empty slices as null. */
export interface PromptCollection {
  prompts: PromptPreset[] | null;
  errors?: string[] | null;
}
