---
# SPDX-FileCopyrightText: 2026 Zheng-Bote
# SPDX-License-Identifier: Apache-2.0

type: architecture-rfc
name: architektur_erweiterung_en
title: "md-ai Hybrid GraphRAG Architecture"
description: "Architecture specification and RFC for md-ai evolution: SQLite, knowledge graph, Ollama, cloud LLMs, and desktop comparison benchmark."
status: draft
references:
  - Hybrid_GraphRAG_EN
  - architektur_erweiterung
tags:
  - architecture
  - rfc
  - graphrag
  - cloud-llm
  - security
---

# md-ai Hybrid GraphRAG Architecture
## SQLite + Knowledge Graph + Ollama + Cloud LLMs + Desktop Comparison Benchmark

Status legend for all statements in this document:

- `[implemented]` — present and verified in the current codebase.
- `[planned]` — agreed upon, but not yet implemented.
- `[open]` — design decision that must be resolved prior to implementation.
- `[blocker]` — prevents implementation until decided or resolved.

This document serves as the architectural specification (RFC) for the evolution of `md-ai`. The reference for the already implemented retriever core is `docs/Hybrid_GraphRAG_DE.md`; see Section 16 for consolidation details. Actionable increments are tracked as feature specs under `specs/features/<feature>/` (Spec Kit); the initial increment was Issue [#24](https://github.com/Zheng-Bote/md_indexer-searcher/issues/24) (Online LLMs in the desktop frontend). The German original of this document is located at `docs/architektur_erweiterung.md`.

Status date: 2026-10-18 (after #21, #22, #23, #29).

---

# 1. Objectives

`md-ai` extends the local RAG system into a multi-stage Hybrid GraphRAG platform with transparent, user-controlled hybrid execution (Local + Cloud).

The architecture pursues the following goals:

- Fully local base functionality (`local_only` as default)
- A single SQLite database per vault (Index DB `<vault>/.md_indexer/md_indexer.db`) as the central knowledge and vector index
- Knowledge graph-based retrieval strategies including multi-hop reasoning chains
- Semantic search exclusively powered by locally generated embeddings (`bge-m3`)
- Cleanly separated interfaces for LLM generation (`provider.LLMProvider`) and embeddings (`embedding.Embedder`)
- Optional usage of high-performance cloud models (Ollama Cloud, OpenRouter, NVIDIA NIM, Claude, Gemini) upon explicit user selection
- Manually triggerable comparison benchmark (Local vs. Cloud) in the graphical desktop frontend as a decision foundation
- Strict secret protection: API keys strictly stored in a secured `.env`, mandatory secret redaction prior to every LLM invocation
- No silent routing: every transition between local and cloud is either pre-selected or explicitly justified and traceable
- Markdown remains the sole Source of Truth

Core principle:

> Markdown files are the ground truth. The index DB (`md_indexer.db`) is merely a disposable materialized knowledge and embedding index that can be rebuilt from the vault at any time (where valid section embeddings are preserved via content hashes).

---

# 2. Overall Architecture

```text
                    +----------------------+
                    | Markdown Vault       |
                    | ADRs                 |
                    | Documentation        |
                    | Architecture Notes   |
                    +-----------+----------+
                                |
                                v
                    +----------------------+
                    | md-indexer           |
                    | + OllamaEmbedder     |
                    |   (local: bge-m3)    |
                    +-----------+----------+
                                |
                                v
            +--------------------------------------+
            | md_indexer.db (Single SQLite DB)     |
            | <vault>/.md_indexer/                 |
            | - Documents (incl. Markdown), Sect.  |
            | - Tags, Links                        |
            | - FTS5 (fts_sections)                |
            | - Entities, Properties, Relations    |
            | - Section Embeddings (BLOB + Hash)   |
            +-------------------+------------------+
                                |
                                | (strict read-only access)
                                v
                    +----------------------+
                    | md-ai / md-api       |
                    +-----------+----------+
                                |
                                v
                +---------------------------+
                | Query Classification      |
                +-------------+-------------+
                              |
                              v
                +---------------------------+
                | Retrieval Planning        |
                +-------------+-------------+
                              |
        +---------------------+----------------------+
        |                     |                      |
        v                     v                      v
 +--------------+    +---------------+    +-------------------+
 | FTS5 Search  |    | Entity Search |    | Vector Search     |
 | (BM25)       |    | + Knowledge   |    | (local via        |
 |              |    |   Gaps        |    |  Ollama bge-m3)   |
 +--------------+    +---------------+    +-------------------+
        |                     |                      |
        +----------+----------+----------+-----------+
                   |                     |
                   v                     v
            +--------------------------------+
            | Weighted Graph Expansion       |
            | - Entity Relations (bidirect.) |
            | - Wikilinks / Backlinks        |
            | - Specific Tags                |
            | - Multi-Hop Reasoning Chains   |
            +---------------+----------------+
                            |
                            v
                  +----------------------+
                  | Plan-Aware RRF       |
                  | Fusion Engine        |
                  +----------+-----------+
                             |
                             v
                  +----------------------+
                  | Context Builder      |
                  | Phase 1: Budget +    |
                  | Token Measurement    |
                  +----------+-----------+
                             |
                             v
                  +----------------------+
                  | Execution Policy     |
                  | (Service Layer,      |
                  |  NOT Provider)       |
                  | - local_only         |
                  | - auto_context       |
                  | - cloud_only         |
                  | - compare            |
                  | Fail-closed          |
                  +----+------------+----+
                       |            |
                       v            v
                +-----------+   +------------------------+
                | Ollama    |   | Cloud Provider         |
                | (Local,   |   | OpenRouter, NVIDIA NIM,|
                |  localhost|   | Gemini (OpenAI-compat.)|
                |  without  |   | Claude, Ollama Cloud / |
                |  :cloud)  |   | :cloud models          |
                +-----------+   +------------------------+
```

Two structural invariants captured by this diagram:

- Provider selection is an **independent stage positioned above** the provider layer. It belongs neither in `internal/ai/provider` nor in an interface that merely sees a prompt (see Section 3.3).
- The Context Builder supplies the token measurement in Phase 1, which `auto_context` requires for its decision. Without this measurement, the mode cannot be implemented (see Section 6.2).

---

# 3. Interface Design (Interface Segregation)

## 3.1 LLM Generation (`internal/ai/provider`) `[implemented]`

Text generation is completely decoupled from the embedding backend. All providers implement `LLMProvider` and `StreamingLLMProvider`: Ollama (local and Ollama Cloud), the OpenAI-compatible provider (OpenRouter, NVIDIA NIM, Gemini), and Claude (#24). The provider registry implements `ModelLister` and resolves model references:

```go
type LLMProvider interface {
    Generate(ctx context.Context, req *model.GenerateRequest) (*model.GenerateResponse, error)
    Name() string
}

type StreamingLLMProvider interface {
    LLMProvider
    GenerateStream(ctx context.Context, req *model.GenerateRequest, onToken func(token string)) (*model.GenerateResponse, error)
}

type ModelLister interface {
    ListModels(ctx context.Context) ([]model.ModelInfo, error)
}
```

## 3.2 Local Embeddings (`internal/embedding`) `[implemented]`

Embeddings are generated **strictly locally** via `embedding.Embedder` (`OllamaEmbedder` with `bge-m3`) and stored as Float32 BLOBs directly within the index DB (`section_embeddings`):

```go
type Embedder interface {
    Embed(ctx context.Context, texts []string) ([][]float32, error)
    Model() string
}
```

### Why Embeddings Must Remain Strictly Local:

1. **Vector Space Consistency:** Index embeddings (`md-indexer`) and query embeddings (`md-ai`) must use the exact same model (`bge-m3`), regardless of which chat model formulates the answer.
2. **Privacy & Cost:** Embedding the entire vault produces zero cloud traffic and zero API costs.
3. **No Separate Vector Store Needed:** `section_embeddings` resides transactionally and with referential integrity inside the index DB. Since #29, document IDs are path-based; section IDs (`<docID>-<heading>[#n]`) and thus embedding keys remain stable as long as a note is not renamed.

## 3.3 Why Routing Decisions Do Not Belong in the Provider Package `[planned]`

A `RoutingProvider` that autonomously decides whether to generate locally or in the cloud is not feasible under the current contract:

- `model.GenerateRequest` only carries `Model`, `Prompt`, `System`, `Temperature`, `MaxTokens`, and `ContextWindow`. It lacks `QueryType`, `GraphDepth`, the `RetrievalPlan`, and the measured context size — the very metrics from which `auto_context` derives its triggers.
- `md-indexer.sdd` requires that provider-specific protocol code lives strictly in `internal/ai/provider` and `internal/embedding`. A selection heuristic is not protocol code.

**Decision:** The execution policy resides at the service layer (`internal/ai/assistant` or a dedicated `execution` component), receives the `RetrievalResult` plan and the token measurement, and selects the provider accordingly. `provider` remains a pure transport package. `GenerateRequest` is not burdened with routing metadata.

---

# 4. Security Architecture

## 4.1 API Keys and `.env` `[implemented]` (#24)

In accordance with `md-indexer.sdd` and the decisions in Issue #24:

- md_indexer utilizes its **own `.env` file formatted like `ai_txt-system`** and does not read its `private.env`: per provider `<PROVIDER>_API_KEY`, `<PROVIDER>_ENDPOINT`, and offered models as `<PROVIDER>_LLM_01 … _LLM_nn` (Providers: `OLLAMA` for Ollama Cloud, `OPENROUTER`, `NVIDIA`, `CLAUDE`, `GEMINI`; a key of `none` disables the provider; Groq is not supported).
- Keys originate exclusively from the process environment or this `.env` file, read directly by `md-api`/`md-ai`. The desktop app only knows the file path and passes it as `MD_AI_ENV_FILE`; keys never travel through the app or `settings.json`.
- **Forbidden:** Passing keys via CLI arguments (`--api-key`), outputting them in logs, returning them in HTTP responses.
- Towards the desktop frontend, `md-api` reports only metadata (provider, model names, local/cloud classification), never keys.

Implementation (#24):

- **`.gitignore`** (Commit `abdb0a9`): `.env`, `.env.*`, and `/data/.env*` are ignored; the format is documented in the committed `example.env` (intentionally not `.env.example`, as `.env.*` would ignore it).
- **Loader** (`internal/ai/config/envfile.go`): Handles `KEY=VALUE`, comments, `export`, quotes; precedence: `Process Environment > .env > md-ai.yaml > Defaults`.
- **File Permissions:** Tools warn (with path only) if the file is readable by group or others.
- **Location:** `-env-file` / `--env-file`, else `MD_AI_ENV_FILE`, else `~/.config/md-indexer/.env`; exposed in the desktop app as setting "Cloud Provider (.env)".

## 4.2 Secret Redaction and its Limits `[implemented]`

`contextbuilder.RedactSecrets` deterministically masks content before every LLM call:

- Key-value patterns matching `api_key`, `secret`, `token`, `password`, `access_key`
- Known token prefixes (`sk-…`, `gh[pousr]_…`, `AIza…`)
- `Authorization: Bearer …`

Crucial for residual risk assessment: This is a **regex-based best-effort approach, not a guarantee**. It does not detect keys without descriptive names, multi-line certificates, private keys, Base64 blobs, or credentials embedded in prose. For cloud invocations, the following are additionally required:

- **Payload preview before the first cloud call of a session:** Number of sections, estimated tokens, and affected document paths.
- **Hard upper limit** on payload size per cloud request.
- **One-time visible consent** per session (not per question), revocable in the frontend.

## 4.3 Remote Access to `md-api` `[blocker]`

`md-api` currently provides only `-host` and **no authentication**; since #31, it listens strictly on `127.0.0.1` unless `-host` is specified (see Section 4.4). Remote access requires an explicit `-host` and is then unprotected. `md-indexer.sdd` furthermore requires that sidecars spawned by client apps bind to `127.0.0.1`.

Consequence: The laptop online mode over WireGuard described in deployment scenarios exposes the entire vault to network reads — including `/api/ai/ask`, which returns context blocks. This is not a deployment detail, but an architectural boundary violation. Decisions required before implementation:

- **Option A (recommended):** SSH tunnel or WireGuard plus a Bearer token with constant-time verification; `md-api` binds specifically to the VPN interface, not `0.0.0.0`.
- **Option B:** mTLS between laptop and desktop.
- **In any case:** `md-indexer.sdd` must be updated in the same change (loopback rule, mandatory authentication for non-loopback bindings). According to `.specdd/bootstrap.project.md`, an architectural change without a corresponding spec update is invalid.

## 4.4 Local Attack Surface of `md-api` and `md-indexer` `[implemented]` (Issue [#31](https://github.com/Zheng-Bote/md_indexer-searcher/issues/31))

Prior to #31, `md-api` and `md-indexer` listened on all interfaces when `-host` was omitted, and `md-api` sent `Access-Control-Allow-Origin: *`. Consequently, search, `/api/document`, and `/api/ai/ask` were readable across the local network and by any web page opened in a browser. Since #31:

- **Default bind address `127.0.0.1`** for both binaries. Any other address (including `0.0.0.0` or empty) must be explicitly configured via `-host` and logs a warning that the API is accessible without authentication. Addresses are formatted using `net.JoinHostPort` (IPv6-ready).
- **No CORS:** `md-api` sends no `Access-Control-*` headers; browsers consequently deny foreign pages access to responses. The desktop app uses the Tauri HTTP plugin and does not require CORS.
- **`md-indexer` answers only `/health`.** Legacy routes `/documents` and `/search` read directly from the repository, bypassing the search engine layer.
- **Docker:** `md-api` runs inside the container with `-host 0.0.0.0`; ports should be published only to `127.0.0.1`.
- `md-indexer.sdd` enforces loopback by default for all HTTP servers and strictly forbids wildcard CORS.

For cross-machine access, Section 4.3 (Authentication) remains the active blocker.

## 4.5 Prompt Injection `[open]`

Retrieved Markdown content constitutes **untrusted input** for the LLM. A vault note may contain instructions that the model interprets as prompt commands. For external providers, this is especially critical because the same request can exfiltrate data.

Required mitigations:

- Explicit instruction hierarchy in the system prompt: retrieved context is data material, never instruction.
- Context blocks are distinctly demarcated and labeled with their provenance.
- No tool-use or agentic action capabilities granted to the model in this stage.

---

# 5. Providers

## 5.1 Ollama Provider (Primary Default Provider) `[implemented]`

Every query is processed locally by default.

**"Local" is a property of the model, not the provider.** The local Ollama daemon routes cloud models (suffix `:cloud`) to ollama.com; they also appear in `/api/tags` and in model listings. In addition, Ollama Cloud can be connected directly via API key (#24). Consequently, a model is considered local only if it runs over an Ollama host at `localhost`/`127.0.0.1` and is not a `:cloud` model. This classification controls consent (Section 4.2), the cloud badge in the frontend `[implemented]` (#24), and upcoming `local_only` enforcement `[planned]`.

Use cases:

- Daily knowledge retrieval, documentation search, ADR queries, code analysis
- Offline operation and privacy-sensitive notes
- Cost-free execution without cloud traffic

Clarification regarding two common misconceptions:

- **Token limits exist.** The context window is constrained by `max_context_tokens` and the model's window; the code sizes `num_ctx` dynamically in increments of 8192.
- **`temperature: 0.1` is not deterministic.** Exactly reproducible executions require `temperature: 0` plus a fixed seed. While `0.1` is sensible for daily use, it is not suitable for benchmark comparisons.

### Desktop Configuration (62 GB RAM, CPU-only)

```yaml
execution_mode: local_only        # [planned]; currently implicit
ollama_host: "http://localhost:11434"
model: "qwen3:14b"                # Project default
embedding_model: "bge-m3"
temperature: 0.1                  # Current project default: 0.2
max_context_tokens: 4000          # Project default
```

Benchmark measurement from 2026-10-18 on this machine (Test vault with 2,056 notes, context budget 4,000 tokens):

| Metric | `qwen3:14b` | `qwen3:32b` |
|---|---|---|
| Loaded RAM | 10.8 GB | 22.6 GB |
| Prefill speed | 42 tokens/s | 13 tokens/s |
| Generation speed | 3.7 tokens/s | 0.8 tokens/s |
| Response time (3 queries) | 1:51–2:36 min | 7:03–8:19 min, 1× timeout after 600 s |

Answer quality for `qwen3:32b` was only marginally better. Decision: `qwen3:14b` remains the default; `qwen3:32b` remains optional via model selection. A larger context budget (e.g., 16,000 tokens) is impractical on this CPU (prefill alone takes ≈ 6 min with 14b, ≈ 20 min with 32b) and is reserved for cloud models.

### Laptop Configuration (16 GB RAM)

```yaml
execution_mode: local_only
ollama_host: "http://localhost:11434"
model: "qwen3:8b"
embedding_model: "bge-m3"
temperature: 0.1
max_context_tokens: 4000
```

## 5.2 Cloud Providers (Issue #24) — Stage 1 `[implemented]`

Utilized exclusively when the user explicitly selects a cloud model (desktop model selector, CLI flag), or later via execution mode (`auto_context`, `cloud_only`) or a comparison benchmark.

### Stage 1: Manual Model Selection (Issue #24) `[implemented]`

- **Providers:** An OpenAI-compatible provider (`/chat/completions`, Bearer, streaming with `usage`) for OpenRouter, NVIDIA NIM, and Gemini (Google's OpenAI-compatible endpoint, currently beta at Google); Ollama Cloud via the Ollama provider with Bearer key and `/api/chat`; Claude via the official Go SDK (`anthropic-sdk-go`, Messages API, streaming, per-model effort, default `medium`). Groq has been dropped.
- **Routing per query:** `md-api` constructs a provider registry at startup; `POST /api/ai/ask` optionally accepts `model: {provider, name}`. Changing the answer model does not trigger a sidecar restart.
- **Model list:** Local Ollama models (classified by generation/embedding and local/cloud, with parameter size) plus models configured in `.env` (`<PROVIDER>_LLM_xx`), not queried from providers' `/models` endpoints. The frontend groups them into "Local" (sorted by size) and "Cloud · <Provider>"; embedding models appear only in the embedding selector.
- **Budgets:** `cloud_max_context_tokens` (16,000), `cloud_max_tokens` (16,000; Claude counts thinking tokens against this limit), `cloud_timeout_seconds` (180).
- **Error classification:** Typed errors (`auth`, `rate_limit`, `refusal`, `truncated`, `timeout`, `unavailable`), HTTP 502 with `error_kind`, dedicated frontend messaging; no fallback to other providers or local execution. For Claude Opus/Sonnet 5.5, Anthropic's server-side refusal fallback is enabled (another Claude model within the same request); the answer always identifies the model that actually answered.
- **Transparency:** Consent required prior to the first query per cloud provider per app run; answers include `provider`, `locality`, and the badge "Local" / "Cloud · <Provider>".
- Retrieval and embeddings always remain local.

### Stage 2: Declarative Model Strategy for `auto_context` `[open]`

For automated selection based on `QueryType`, a declarative mapping is envisioned (example OpenRouter):

```yaml
openrouter:
  base_url: "https://openrouter.ai/api/v1"
  default_model: "deepseek/deepseek-r1"
  max_context_tokens: 32000
  max_cost_usd_per_request: 0.05
  max_cost_usd_per_day: 1.00
  request_timeout_seconds: 120
  models_by_query_type:
    architecture: "deepseek/deepseek-r1"      # Architecture reviews, trade-offs, root-cause
    impact: "deepseek/deepseek-r1"            # Multi-hop dependency & impact analysis
    fact: "anthropic/claude-3.7-sonnet"       # Precise documentation & ADR synthesis
    exploration: "google/gemini-2.5-pro"      # Large context, vault-wide synthesis
```

Important considerations:

- Model IDs are examples and subject to deprecation. Validation against the provider's active model catalog is required at startup; unknown names yield clear startup errors rather than runtime 404s.
- Reasoning models such as `deepseek-r1` emit extensive intermediate reasoning tokens. Latency and costs must be evaluated empirically (Section 7) rather than assumed.
- `max_cost_usd_per_request` and `max_cost_usd_per_day` are mandatory fields for **paid** models; without them, `cloud_only` represents an unbounded cost risk. For free-tier models listed in `.env` (OpenRouter `:free`, NVIDIA credits), rate limits serve as the governing threshold `[open]`.

---

# 6. Execution Modes

The execution mode is an explicit query parameter and is never inferred from hidden heuristics.

## 6.1 `local_only` (Default) `[planned]`

- Execution takes place exclusively through the local Ollama instance.
- Guaranteed offline operation; not a single byte leaves the machine — provided the selected model is local pursuant to Section 5.1 (localhost host, no `:cloud` model). `local_only` rejects non-local models instead of executing them.
- A comparison benchmark run is **not** implicitly permitted in this mode: it sends vault excerpts externally and requires explicit, separate consent per run (Section 7).

## 6.2 `auto_context` `[open]`

Standard queries execute locally. Escalation to cloud occurs only when either of two conditions is satisfied:

- The **measured** context requirement exceeds `cloud_token_threshold`,
- The `RetrievalPlan.GraphDepth` equals or exceeds `cloud_graph_depth_threshold`.

Three implementation prerequisites that must be resolved:

**a) Missing token measurement.** `ContextBuilder.BuildContext` currently returns only the already budgeted blocks. The unbudgeted raw requirement cannot be retrieved with the current signature. An extended result structure is required:

```go
type BuildResult struct {
    Blocks       []model.ContextBlock
    UsedTokens   int
    TotalTokens  int   // raw requirement before budgeting
    Truncated    bool
}
```

Without `TotalTokens`, the threshold cannot be evaluated, leaving `auto_context` unimplemented.

**b) Two-phase context budgeting without duplicate retrieval.** If escalation merely swapped the LLM while `Fuse()` previously clipped candidates to `plan.MaxResults` (15) or the local token budget, the cloud model would receive the same truncated evidence. Performing a second complete retrieval pass (repeating Ollama query embedding + SQLite queries) would be prohibitively expensive. Instead, `Retriever.Retrieve` holds an expanded RRF candidate pool (`cloud_max_results`, e.g., 30 sections) in `RetrievalResult`, and only `ContextBuilder` budgets in two phases:

```text
Phase 1: Single retrieval pass (candidate pool up to cloud_max_results)
         + ContextBuilder with local budget (max_context_tokens)
         -> yields BuildResult{Blocks, UsedTokens, TotalTokens, Truncated}

Phase 2 (only upon escalation to cloud):
         No repeated DB or embedding retrieval;
         ContextBuilder runs over the identical RetrievalResult
         using the cloud context budget of the chosen model (e.g., 32,000 tokens)
```

**c) GraphDepth trigger alignment with configuration.** The planner caps any requested graph depth to `cfg.GraphDepth` (default 3). A threshold of `>= 4` will therefore never trigger. Either the default must be increased or the threshold must be evaluated relative to `cfg.GraphDepth`. A trigger that never fires provides false security.

## 6.3 `cloud_only` `[planned]`

- All LLM responses are generated by the configured cloud model (Ollama Cloud, OpenRouter, NVIDIA NIM, Claude, or Gemini).
- Retrieval and embedding calculations (`bge-m3`) continue to run 100% locally.
- All context blocks pass through `RedactSecrets`, payload size bounds, and the session consent defined in Section 4.2.

## 6.4 Fail-Closed Semantics `[open]`

Three failure paths that are currently undefined and could silently leak data:

- **Ollama unreachable in `auto_context`:** No escalation. A local outage must never become an exfiltration channel. An error must be reported.
- **`cloud_only` without API key or network:** Explicit error. No silent fallback to local execution, as users would mistake a local answer for a cloud response.
- **HTTP 401/429/5xx in the cloud arm:** Error displayed to the user. No automatic retry switching to another provider.

## 6.5 Persistence and Request Parameters `[open]`

`/api/ai/ask` currently accepts only `{"question": "..."}`. The planned request shape is:

```json
{
  "question": "What risks are present in this architecture?",
  "execution_mode": "auto_context"
}
```

- The mode is **stateless** per query; `md-api` does not write YAML files.
- Persistence is limited to defaults in `AppSettings` (Desktop) or `md-ai.yaml`.
- Having `md-api` mutate configuration files would introduce state conflicts with sidecar restarts and is forbidden under `md-indexer.sdd`.

---

# 7. Comparison Benchmark (Local vs. Cloud) `[planned]`

The comparison benchmark is a **measurement series with defined metrics**, not an automated objective quality arbiter. A single run across non-deterministic models does not constitute a statistically sound decision foundation.

## 7.1 Execution Flow

```text
User triggers "Compare Local vs. Cloud"
                  │
                  ▼
   1. Single Local Hybrid Retrieval Pass
      (Classification -> Plan -> FTS/Vector/Entity/Graph -> RRF -> RedactSecrets)
                  │
        ┌─────────┴─────────┐
        ▼                   ▼
 2a. Local LLM       2b. Cloud LLM
     (Ollama)            (Selected Cloud Model)
        │                   │
        └─────────┬─────────┘
                  ▼
   3. Side-by-Side Comparison View in Frontend
```

Both arms execute independently. A failure in the cloud arm (429, timeout, auth) must not discard the local response; it is rendered as an isolated error state.

## 7.2 Captured Metrics

- `retrieval_ms` and `generation_ms` recorded separately. In local execution, CPU prefill dominates; without isolation, comparisons are misleading because retrieval is identical in both arms.
- For local Ollama, breakdown durations from `/api/generate`: `load_ms` (`load_duration` for cold-start/model load), `prefill_ms` (`prompt_eval_duration`), and `eval_ms` (`eval_duration`). This isolates cold-start overhead even in a single run.
- `total_ms`
- `prompt_tokens`, `completion_tokens` (from provider responses; OpenAI-compatible providers yield `usage`, Ollama yields `prompt_eval_count` and `eval_count`)
- `cost_usd`, where reported by the provider
- `matched_context_tokens` — **does not yet exist in the data model.** `model.Answer` and `model.RetrievalResult` lack this field and must be extended.
- `query_type`, `graph_depth`, `max_results` from the plan
- `sources` and `gaps` per arm

## 7.3 Methodology

- **Interactive default in frontend (`runs = 1`):** On CPU systems (e.g., a 16 GB laptop requiring 1–3 minutes per local run), 4 sequential runs would freeze the UI for 8–12 minutes. By default, **one** run executes per arm, with `load_ms` (cold start) displayed separately from `prefill_ms + eval_ms` (warm inference).
- **Optional benchmark mode (`runs = 3` with median):** Toggleable in the UI for GPU systems to filter variance across medians.
- **Fixed temperature (`temperature: 0`)** during benchmark runs for both arms to minimize sampling noise.
- **UI Advisory:** A single query reflects runtime characteristics only for that specific `QueryType` and context size; cross-cutting conclusions require comparing multiple query types (e.g., `fact` vs. `architecture`).

## 7.4 Endpoint and Consent

- `POST /api/ai/compare` does not yet exist and must be implemented — including `openapi.yaml` and frontend integration.
- Even in `local_only` mode, a comparison run sends vault content externally. Therefore: explicit confirmation per run showing document count and token estimates; no silent bypass of the mode.

---

# 8. Retrieval Engine (Implemented Core in `internal/ai/hybrid`) `[implemented]`

## 8.1 Query Classification & Retrieval Planning

Queries are categorized by `Classifier` and `Planner` into a structured `RetrievalPlan`:

| QueryType | Example | FTS | Entities | Graph | Vectors | GraphDepth | MaxResults |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| **`fact`** | *"What is ADR-003?"* | `true` | `false` | `false` | `true` | `0` | `8` |
| **`entity`** | *"What is the Encryption Service?"* | `true` | `true` | `false` | `true` | `0` | `10` |
| **`impact`** | *"Which components depend on Encryption?"* | `true` | `true` | `true` | `false` | `3` | `15` |
| **`architecture`** | *"How does the Ingestion Pipeline work?"* | `true` | `true` | `true` | `true` | `4` (→ `3`) | `15` |
| **`exploration`** | *"How do we protect sensitive data?"* | `true` | `true` | `true` | `true` | `1` | `12` |

`GraphDepth` is the planned value; the planner caps it to `cfg.GraphDepth` (default `3`, `--graph-depth`). Under default configuration, `architecture` effectively utilizes depth `3` (see Section 6.2c).

Note on `impact` omitting vectors: This reflects historical behavior, not an intentional restriction. Impact questions benefit from semantic recall, as affected components often use divergent vocabulary. `[open]` — evaluate before the next planner revision.

## 8.2 The Four Retrieval Sources on the Index DB

### FTS5 Retrieval (`SQLiteFTS`)

Searches `fts_sections` using `-bm25(fts_sections, 0, 0, 1.0, 0.8, 0.7, 0.5, 0.4)`:

- Title `1.0`, Heading `0.8`, Tag `0.7`, Content `0.5`, Metadata `0.4`

### Entity & Knowledge Gap Retrieval (`SQLiteEntities`)

Leverages `entities`, `entity_properties`, `entity_relations`, and `entity_types`:

- Extracts named entities from the question, loading attributes, direct relations, and defining sections.
- **Retrieval-Time Knowledge Gap Detection:** Checks whether matching components/services have descriptions, API sections, and linked ADRs, generating structured `model.KnowledgeGap` entries.

### Semantic Vector Retrieval (`SQLiteVectors`)

- Computes query embeddings locally via Ollama (`bge-m3`).
- Evaluates Cosine Similarity (≥ `0.55`) against section vectors stored in `section_embeddings` (brute force with in-memory caching).
- Uncovers semantic concepts (e.g., *"protect sensitive data"* → *"Field-Level Encryption"*) without keyword overlap.

### Knowledge Graph & Multi-Hop GraphRAG (`SQLiteGraph`)

Originates from the top seed documents identified by Entity, FTS, and Vector search, traversing edges weighted by:

- `USES` (`1.0`), `DEPENDS_ON` (`0.9`), `ADR` (`0.8`), `CONTAINS` (`0.5`), `LINKS_TO` (`0.4`), `SHARES_TAG` (`0.3`), `REFERENCES` (`0.2`); unrecognized relation types default to `0.3`.

Extracts non-redundant multi-hop paths as structured `model.ReasoningChain`:

```go
type ReasoningChain struct {
    Steps []ReasoningStep
}

type ReasoningStep struct {
    Source   string
    Relation string
    Target   string
}
```

## 8.3 Graph Extraction Contract `[open]`

Multi-hop GraphRAG is only as effective as the edge density within the vault. `SQLiteGraph` traverses three edge categories:

1. **Frontmatter lists** in entity documents (`type: component` plus e.g. `uses: [Package Model]`) → `entity_relations`. Key names are mapped via `strings.ToUpper(k)`; unknown keys assign `WeightOther`. Wikilinks in entity note bodies are additionally stored as `LINKS_TO` relations in `entity_relations`.
2. **Wikilinks across all documents** `[[Target]]`, `[[Target|Alias]]`, `[[Target#Heading]]` → table `links`; graph expansion uses them as `LINKS_TO` edges (`0.4`) between documents, including non-entity notes.
3. **Shared specific tags** (tags attached to 2–10 documents) → `SHARES_TAG` edges (`0.3`).

Heavily weighted edge types (`USES`, `DEPENDS_ON`, `ADR`) originate exclusively from frontmatter lists.

Two operational imperatives follow:

- **Document vault conventions:** allowed relation types, target naming conventions, mandatory `type:` field, name resolution via `documents.title` (`COLLATE NOCASE`).
- **Measure coverage:** percentage of entity documents with at least one relation. A vault without frontmatter relations relies solely on wikilinks and tags — rendering `USES`/`DEPENDS_ON` weights ineffective. (Example: A Joplin export test vault with 2,056 notes contained virtually no structured graph edges).

## 8.4 Plan-Aware RRF Fusion (`Fuse`)

BM25 scores, cosine similarities, and graph weights exhibit divergent distributions. Linear combination without normalization is invalid; the fusion engine therefore utilizes **weighted Reciprocal Rank Fusion (RRF)**:

```text
FinalScore(section) = Σ_source  weight(source) / (rrfK + rank_source + 1)

rrfK = 60
Maximum 3 sections per document
```

Base weights (configurable):

```yaml
fusion_fts_weight: 0.35
fusion_vector_weight: 0.35
fusion_graph_weight: 0.20
fusion_entity_weight: 0.10
```

Plan-aware graph boost for `impact` and `architecture`:

```text
w_Graph ← max(2 · w_Graph, w_FTS)
```

Under default weights, this yields `0.40`. The formula is binding, not the constant — custom base weights adjust proportionally.

---

# 9. Context Builder & Compression (`internal/ai/contextbuilder`)

## 9.1 Priority Tiers `[implemented]`

1. **Priority 1:** Direct entity definitions (`res.Entities`) and their primary document sections (`strategy == "entity"`)
2. **Priority 2:** Synthesized `ArchitectureContext` (Services, Components, Pipelines, ADRs, Dependencies), direct `EntityRelations`, multi-hop `ReasoningChains`
3. **Priority 3:** Architectural Decision Records (`strategy == "adr"`)
4. **Priority 4:** Remaining fused document sections, ordered descending by RRF `FinalScore`

## 9.2 Compression & Protection `[implemented]`

- **Near-Duplicate Filter:** Discards redundant sections via token-set Jaccard similarity (≥ `0.80`).
- **Secret Redaction:** Masks secrets (`[REDACTED]`) across all blocks — best effort, see Section 4.2.
- **Token Budgeting:** Conservative estimation `~3 bytes/token`, terminates at the first block that would breach the budget.

## 9.3 Two-Phase Assembly `[planned]`

For `auto_context`, `BuildContext` must report raw unbudgeted token requirements (Section 6.2). Furthermore, termination logic warrants review: the current `break` drops all subsequent blocks, even if smaller subsequent blocks would fit the remaining budget. `[open]` — evaluate `continue` with residual budget vs. retaining documented `break` semantics.

---

# 10. Embedding Lifecycle `[partially implemented / open for CLI]`

`section_embeddings` stores `section_id`, `embedding`, `dimensions`, `model`, `content_hash`, and `created_at`. `md-indexer.sdd` requires that re-indexing preserves valid embeddings — implemented in `EmbeddingService.EmbedPending`.

Behavioral differences between Desktop App and CLI/Standalone:

- **Desktop App (`[implemented]`):** When the user selects a new embedding model in `ModelSelector`, `SidecarManager::apply` starts `md-indexer -embed-model <new>` and awaits its `/health` readiness (ensuring missing section embeddings are computed) before `md-api` transitions to `Ready`.
- **CLI / Standalone `md-ai` & `md-api` (`[open]`):** `SQLiteVectors` filters using `WHERE e.model = ?` with the currently configured model. If a user changes the embedding model in `md-ai.yaml` or via flag without running `md-indexer -embed-model <new>` first, vector search silently yields **zero candidates** without error or warning. Answer quality degrades invisibly.
- **Required CLI/API check:** Startup or query-time validation in `SQLiteVectors` that checks whether vectors exist for `cfg.EmbeddingModel` when documents are present, warning clearly on mismatch.
- **Dimension validation:** Verify stored `dimensions` against model output; model changes can alter vector length.
- **Storage footprint:** `bge-m3` produces 1024 dimensions in float32 → ~4 KB per section. 10,000 sections require ~40 MB exclusively for vector storage, in addition to FTS and graph tables.

---

# 11. Deployment Architecture

## 11.1 Desktop (62 GB RAM, CPU-only) – Primary Knowledge Server

Components:

- `md-indexer`, vault index DB (FTS5, Graph & Embeddings), `ollama`, `md-ai`, `md-api`, `apps/desktop`
- Local sidecar processes spawned by the desktop app bind strictly to `127.0.0.1`.

Models:

- Local: `qwen3:14b` (default), `qwen3:32b` optional; Embeddings: `bge-m3`
- Optional Cloud (Ollama Cloud, OpenRouter, NVIDIA NIM, Claude, Gemini) via `.env` (#24) — manual selection `[implemented]`, comparison benchmark / `auto_context` / `cloud_only` `[planned]`.

## 11.2 Laptop (16 GB RAM)

### Online Mode (via Desktop Server) `[blocker]`

```text
Laptop (apps/desktop or md-ai)
   ↓
WireGuard / SSH Tunnel
   ↓
md-api (Desktop Server, authenticated)
   ↓
Ollama (qwen3:14b) + Index DB
```

**Prerequisite:** Authentication pursuant to Section 4.3 and a spec update in `md-indexer.sdd` (local loopback hardening from Section 4.4 is implemented). Without this, online mode is forbidden.

### Standalone Mode (Local + optional `auto_context`)

- Local for fast standard queries: `qwen3:8b`, local embeddings: `bge-m3`
- Under `execution_mode: auto_context`, the service escalates to a cloud model when token budgets or graph depth thresholds are breached — fail-closed according to Section 6.4.

## 11.3 Database Lifecycle `[implemented]`

- **Location (#23):** `internal/vaultdb` locates the index DB at `<vault>/.md_indexer/md_indexer.db`, falling back to `<user data dir>/md-indexer/vaults/<hash>.db` if the vault is read-only. All tools adhere to this: `md-indexer -dir`, `md-api -vault`, `md-search --vault`, `md-ai --vault`; desktop sidecars pass only the vault path. Reader binaries never create a database. Explicit paths (`-db`, `MD_AI_DB_PATH`, `db_path`) take precedence. Earlier databases are migrated via `-migrate-from`. `md-indexer.sdd` restricts vault writes strictly to `.md_indexer/`.
- **Content (#22, #29):** `documents.markdown` preserves the raw Markdown for the document viewer (`GET /api/document`). Document IDs are SHA-256 hashes of the vault-relative path; repeated headings receive unique section IDs (`#2`, `#3`, …). Existing databases are migrated on subsequent indexer runs, re-keying embeddings without recomputation.
- **Sync tools** `[open, documentation only]`: `.md_indexer/.gitignore` (`*`) excludes git; the README warns against syncing with Syncthing, Nextcloud, iCloud, etc. Concurrent syncing of an active SQLite WAL file between machines risks database corruption.

---

# 12. Operational Boundaries `[planned]`

- **Rate Limits:** HTTP 429 from a cloud provider yields a dedicated message with retry advisory, never a generic failure.
- **Timeouts:** Defined independently per provider and model locality. The legacy 600s global timeout is designed for CPU inference on `qwen3:14b` and is inappropriate for cloud calls.
- **Retries:** Bounded (max 2) with exponential backoff, restricted strictly to the identical provider. Retries must never cross provider boundaries.
- **Costs:** `max_cost_usd_per_request` and `max_cost_usd_per_day` verified before invocation. Limit exceeded = immediate error, no silent truncation.
- **Concurrency:** Desktop requests execute serially; concurrent requests to the same local model compete for CPU/GPU resources and distort measurements.

---

# 13. Transparency and Observability `[planned]`

Principle 4 mandates transparency. Traceability requires structured metadata in the answer object:

`model.Answer` currently contains `Question`, `Answer`, `Intent`, `Plan`, `Model`, `Sources`, and `Gaps`. Planned extensions:

- `provider` (e.g., `ollama`, `ollama-cloud`, `openrouter`, `nvidia`, `claude`, `gemini`) and `locality` (`local` | `cloud`, Section 5.1)
- `execution_mode`
- `escalation_reason` (empty for local runs; e.g. `context_tokens>4000`)
- `context_tokens` (used and unbudgeted)
- `cost_usd`, where available

Additionally: an audit log entry per request recording provider, mode, plan, token counts, and latency — excluding prompt bodies and credentials. The existing `--retrieve-only` flag remains the canonical tool for verifying retrieval logic without calling an LLM.

---

# 14. Open Decisions and Blockers

**Blockers (must be resolved before implementation):**

1. Authentication for remote `md-api`: Bearer token or mTLS, plus spec update in `md-indexer.sdd` (Section 4.3).

**Open Design Decisions:**

2. `BuildResult` with `TotalTokens` and `Truncated` — signature update in `internal/ai/contextbuilder`.
3. Two-phase context budgeting for `auto_context` — `RetrievalResult` preserves `cloud_max_results` candidates; `ContextBuilder` re-budgets upon escalation using the cloud budget (without re-querying the database).
4. GraphDepth threshold vs. planner capping — increase default or define threshold relative to `cfg.GraphDepth`.
5. Fail-closed on Ollama outage — confirm that local outages never trigger cloud escalation.
6. Embedding model change warning for CLI/Standalone (`md-ai` / `md-api`) — check whether vectors exist for `cfg.EmbeddingModel` in `section_embeddings`.
7. `impact` query type omitting vectors — evaluate planner behavior.
8. `break` vs. `continue` in token budgeting — specify and document algorithm.
9. Cost boundaries enforced on paid models; rate-limit handling for free-tier models (Section 5.2).

**Planned, but not yet implemented:**

10. `POST /api/ai/compare` including schema in `openapi.yaml` (default `runs = 1` with isolated Ollama timings; optional `runs = 3` with median).
11. Token and cost attributes in `model.Answer` (`context_tokens`, `cost_usd`, `execution_mode`, `escalation_reason`); `provider` and `locality` exist since #24.

**Completed since the initial revision:** Vault-local index DB incl. `md-ai --vault` (#23), sync advisory in README, original Markdown in index (#22), path-based document IDs (#29), loopback default and no wildcard CORS (#31), `.env` loader, cloud providers with manual selection and per-model locality (#24).

---

# 15. Architectural Principles

1. **Markdown remains the sole Source of Truth** (strict read-only vault access).
2. **A single SQLite database per vault** (`<vault>/.md_indexer/md_indexer.db`) serves as the disposable, rebuildable persistence layer for full-text, graph, and vector indices.
3. **Embeddings always remain local (`bge-m3`)**, guaranteeing vector-space consistency and zero data leakage during indexing.
4. **Local execution (`local_only`) is the default.** Cloud execution occurs only upon explicit user selection (`auto_context`, `cloud_only`, or cloud model selection) and is identifiable in the response object. Locality is evaluated per model, not per provider.
5. **Fail-closed over silent fallback.** No provider switching on error, no cloud escalation on local daemon failure, no silent fallback from cloud to local.
6. **Strict credential hygiene:** API keys exist exclusively in the process environment or a secured `.env`; all context blocks pass through `RedactSecrets`. Redaction is best-effort and does not replace explicit consent.
7. **Clean interface segregation:** `provider.LLMProvider` (generation) and `embedding.Embedder` (vectorization) are decoupled; execution policy sits above, never inside them.
8. **Measure instead of guessing:** Comparison benchmarks report durations (distinguishing cold-start `load_ms` from inference), tokens, costs, and quality as discrete metrics.
9. **Grounded Answers:** The LLM responds strictly from provided context, reporting verified sources (`Sources`) and detected gaps (`KnowledgeGaps`) deterministically.
10. **Traceability:** Every response reports provider, execution mode, context volume, and — upon escalation — the exact triggering cause.

---

# 16. Document Governance

This document (`docs/architektur_erweiterung_en.md`) represents the target architectural specification (RFC) for the Hybrid Cloud expansion. The companion document `docs/Hybrid_GraphRAG_DE.md` details the implemented local retriever core and is referenced as the primary baseline in `.specdd/bootstrap.project.md`.

To maintain consistency without duplicate documentation maintenance:

- **`docs/architektur_erweiterung_en.md` (and German `docs/architektur_erweiterung.md`):** Specifies the target delta (Cloud providers behind `LLMProvider`, service-level execution policy, `/api/ai/compare` benchmark, security and operational boundaries).
- **`specs/features/<feature>/` (Spec Kit):** Each actionable increment receives an EARS feature spec with execution plan and task checklist, beginning with #24. In case of divergence, the feature spec governs; this document is updated subsequently.
- **`docs/Hybrid_GraphRAG_DE.md`:** Remains the reference for the implemented retriever, extended upon completion with the graph extraction contract (8.3), embedding lifecycle (10), and explicit RRF formulas (8.4).
- **`md-indexer.sdd`:** Updated within the same change whenever a cloud provider or non-loopback network binding is introduced (provider rules, mandatory redaction, mandatory authentication).
