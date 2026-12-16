<div id="top" align="center">
<h1>Markdown Knowledge Indexer & Search Engine</h1>

<p>This project provides a local, lightweight knowledge-graph and search infrastructure for Markdown-based note systems (such as Obsidian).</p>

![License](https://img.shields.io/badge/license-Apache_2.0-green)
![Platform](https://img.shields.io/badge/platform-Linux%20%7C%20Windows%20%7C%20macOS-lightgrey.svg)
[![GitHub release (latest by date)](https://img.shields.io/github/v/release/Zheng-Bote/md_indexer-searcher?logo=GitHub)](https://github.com/Zheng-Bote/md_indexer-searcher/releases)
<br/>
[Report Issue](https://github.com/Zheng-Bote/md_indexer-searcher/issues) · [Request Feature](https://github.com/Zheng-Bote/md_indexer-searcher/pulls)

</div>

---

<!-- START doctoc generated TOC please keep comment here to allow auto update -->

<details>
<summary>Table of Contents</summary>

- [Overview](#overview)
- [Architecture](#architecture)
- [Architectural Principles](#architectural-principles)
- [Setup & Build](#setup-build)
  - [1. Ollama Setup (Local LLM & Embeddings)](#1-ollama-setup-local-llm-embeddings)
  - [2. Build Tools & Binaries](#2-build-tools-binaries)
  - [Docker (Multi-Stage Build)](#docker-multi-stage-build)
- [Usage & Examples](#usage-examples)
  - [Database Location](#database-location)
  - [1. md-indexer (File Watcher & Indexer)](#1-md-indexer-file-watcher-indexer)
  - [2. md-search (CLI Explorer)](#2-md-search-cli-explorer)
  - [3. md-api (REST API)](#3-md-api-rest-api)
  - [4. md-mcp (Model Context Protocol Server & Antigravity Plugin)](#4-md-mcp-model-context-protocol-server-antigravity-plugin)
  - [5. Desktop App (`apps/desktop`)](#5-desktop-app-appsdesktop)
- [Example Use Case & Walkthrough](#example-use-case-walkthrough)
  - [1. Build All Binaries](#1-build-all-binaries)
  - [2. Index the Sample Vault](#2-index-the-sample-vault)
  - [3. Query via CLI Explorer (`md-search`)](#3-query-via-cli-explorer-md-search)
  - [4. Query via REST API (`md-api`)](#4-query-via-rest-api-md-api)
  - [5. Grounded AI Assistant (`md-ai`)](#5-grounded-ai-assistant-md-ai)
    - [Cloud LLM Providers](#cloud-llm-providers)
    - [Single-Shot Query (`ask`)](#single-shot-query-ask)
    - [JSON Output, Dry-Run Retrieval (`--retrieve-only`), Streaming (`--stream`) & Gap Audit (`gaps`)](#json-output-dry-run-retrieval-retrieve-only-streaming-stream-gap-audit-gaps)
    - [Interactive Terminal Session (`chat`)](#interactive-terminal-session-chat)
    - [Evaluating answer quality (`md-ai eval`)](#evaluating-answer-quality-md-ai-eval)
  - [6. Automated Verification](#6-automated-verification)

</details>

<!-- END doctoc generated TOC please keep comment here to allow auto update -->

---

## Overview

The system consists of the following components:

1. **md-indexer**: Monitors Markdown files and incrementally builds a SQLite-based index and knowledge graph (optionally with local section embeddings). Markdown files remain the single source of truth.
2. **md-search**: A CLI knowledge explorer that operates on the SQLite database (without filesystem access) to perform full-text search, backlink, and graph traversal queries.
3. **md-api**: A REST API that exposes the search and graph features over HTTP, plus the grounded AI endpoints when started with `-ai`.
4. **md-ai**: A grounded AI assistant (Hybrid GraphRAG) on top of the index, answering with a local Ollama model or, on explicit choice, a cloud model (Ollama Cloud, OpenRouter, NVIDIA NIM, Claude, Gemini).
5. **md-mcp**: A read-only Model Context Protocol (JSON-RPC 2.0) server exposing vault search, hybrid GraphRAG retrieval, section-level document reading, graph traversal, and optional grounded Q&A over Stdio (default) or Streamable HTTP (`--http`), shipped with an Antigravity (`agy`) plugin template under `plugins/agy/md-vault/`.
6. **Desktop App** (`apps/desktop`): A Tauri + Angular + Spartan-ng client to select a vault and models and ask questions, running `md-indexer` and `md-api` as local sidecars.

## Architecture

![Architecture](docs/diagrams/architecture.svg)

## Architectural Principles

The system is based on the principles of **Clean Architecture**:

- **Source of Truth**: Markdown files in the filesystem are the only truth. The SQLite database is a pure materialized index and can be deleted and rebuilt at any time.
- **Separation of Concerns**: Strict separation between file parsing (`md-indexer`) and query operations (`md-search` & `md-api`). The search layer has no filesystem access and reads exclusively from the database.
- **Clients via API only**: Client apps under `apps/` talk to the system exclusively through `md-api`; they never open the database or the vault files directly.
- **Concurrent Access**: File databases run in SQLite WAL mode with a busy timeout, so `md-indexer` (writer) and `md-api` / `md-search` (readers) can share one database.
- **Graph Engine via Recursive CTEs**: Graph traversals (dependency trees, impact analysis, shortest paths) are executed in SQLite using recursive Common Table Expressions (`WITH RECURSIVE`), avoiding N+1 query loops while remaining CGO-free.

## Setup & Build

### 1. Ollama Setup (Local LLM & Embeddings)

For local semantic search, vector embeddings, and grounded question answering, `md-indexer` uses [Ollama](https://ollama.com).

1. **Install Ollama**:
   - **macOS**: `brew install ollama` or download from [ollama.com/download](https://ollama.com/download)
   - **Linux**: `curl -fsSL https://ollama.com/install.sh | sh`
   - **Windows**: Download installer from [ollama.com/download](https://ollama.com/download)

2. **Start the Ollama daemon** (if not already running as a system service):

   ```bash
   ollama serve
   ```

3. **Pull the default models**:

   ```bash
   # Generation model for grounded answers (RAG)
   ollama pull qwen3:14b

   # Multilingual embedding model for vector search
   ollama pull bge-m3
   ```

4. **Verify installed models**:
   ```bash
   ollama list
   ```

> [!TIP]
> The AI layer can be configured via `~/.config/md-indexer/ai.yaml` or `./md-ai.yaml` (see [`md-ai.example.yaml`](md-ai.example.yaml)). On systems with unified GPU memory (such as Apple Silicon M1/M2/M3/M4 with 16GB+ RAM), the context budget `max_context_tokens` can be raised from `4000` to about `8000` for a 14B model (the desktop app does this automatically per model when `max_context_tokens` is not set, see below): on an M1 Max the prompt prefill runs at ~170 tokens/s, i.e. ~40 s at 8000 and ~90 s at 16000, plus up to ~2 min for a full answer, so keep `timeout_seconds` at `300` or more (see [`docs/benchmarks/context-budget.md`](docs/benchmarks/context-budget.md)).

### 2. Build Tools & Binaries

The project uses a Makefile for building the Go binaries and desktop app.

```bash
# Build all Go components (in ./bin)
make build    # md-indexer
make search   # md-search
make api      # md-api
make ai       # md-ai (grounded AI assistant)
make mcp      # md-mcp (Model Context Protocol JSON-RPC 2.0 server)
make install-mcp                                   # install md-mcp into ~/.local/bin (macOS & Linux)
make install-agy-plugin VAULT=/path/to/vault       # install md-mcp + agy plugin into ~/.gemini/config/plugins/md-vault

# Desktop app (see "Desktop App" below)
make desktop-dev       # build md-indexer + md-api as sidecars and start the app in dev mode
make desktop           # build installable bundles
make desktop-launcher  # install launcher + icon into ~/.local/share (Linux)
make all               # all Go binaries + desktop app release build
make install           # Linux: make all, install binaries into ~/.local/bin (PREFIX=...), menu entry + desktop shortcut

# Build complete macOS Release DMG (Desktop App + Sidecars + CLI Tools + Config)
./build_macos_dmg.sh

# Run all tests
make test
```

### Docker (Multi-Stage Build)

Alternatively, the system can be deployed entirely via Docker:

```bash
docker build -t md-knowledge-system .
docker run -p 8080:8080 -p 8081:8081 -v /pfad/zum/vault:/app/vault md-knowledge-system
```

Inside the container `md-api` runs with `-host 0.0.0.0`, so the published ports work; publish them only to `127.0.0.1` (`-p 127.0.0.1:8081:8081`) unless the API should be reachable from the network.

## Usage & Examples

### Database Location

Each vault gets its own index database, used by all tools and the desktop app:

1. `<vault>/.md_indexer/md_indexer.db` (default). `md-indexer` creates the folder together with a `.gitignore` (`*`), so the database is never committed. Exclude `.md_indexer/` in sync tools (Syncthing, Nextcloud, …) as well: a SQLite file synced between machines can get corrupted.
2. If the vault is not writable: `<user data dir>/md-indexer/vaults/<hash>.db` (`$XDG_DATA_HOME` or `~/.local/share` on Linux, `~/Library/Application Support` on macOS, `%LocalAppData%` on Windows).

`md-indexer` resolves it from `-dir`; `md-api -vault`, `md-search --vault`, `md-ai --vault`, and `md-mcp --vault` (default: current directory) find the existing database and fail with a clear message if the vault has not been indexed yet. An explicit `-db` / `--db` (or `MD_AI_DB_PATH` / `db_path` for `md-ai` / `md-mcp`) always wins, e.g. to keep using an existing `index.db`.

Nothing inside the vault except `.md_indexer/` is ever written.

### 1. md-indexer (File Watcher & Indexer)

Indexes a folder recursively and monitors it for future changes.

```bash
./bin/md-indexer -dir /path/to/obsidian/vault -port 8080

# Compute local section embeddings for vector retrieval (Ollama, e.g. bge-m3):
./bin/md-indexer -dir /path/to/obsidian/vault -embed-model bge-m3

# Force re-parsing all notes and purging excluded (_templates_, .obsidian) or deleted paths
# without dropping existing section_embeddings:
./bin/md-indexer -dir /path/to/obsidian/vault -force

# Use an explicit database file instead of the vault-local one:
./bin/md-indexer -dir /path/to/obsidian/vault -db index.db
```

### 2. md-search (CLI Explorer)

Allows searching the graph from the terminal. It uses the index of `--vault` (default: current directory) unless `--db` is set.

```bash
# Full-text search via FTS5 (title, content, tags)
./bin/md-search --vault /path/to/obsidian/vault search "encryption strategy"

# Format output as JSON (available on all subcommands)
./bin/md-search search "encryption strategy" --json

# Show details for a specific document
./bin/md-search document "ADR-003"

# Impact analysis for an entity (incoming dependencies via recursive CTE)
./bin/md-search impact "Package Model"

# Dependency tree for an entity (outgoing dependencies via recursive CTE)
./bin/md-search graph "Transformation Engine"
```

**Planned CLI subcommands (Roadmap):**

```bash
./bin/md-search entity "Transformation Engine"
./bin/md-search backlinks "Encryption Service"
./bin/md-search relations "Transformation Engine"
```

### 3. md-api (REST API)

Starts an HTTP server that accepts search and graph requests (default port 8081).

```bash
make api-run
# or manually:
./bin/md-api -vault /path/to/obsidian/vault -port 8081
```

**Endpoints:**

- `GET /health`: System status (`{"status":"ok","indexed":true|false}`)
- `GET /api/search?q=...`: FTS5 full-text search
- `GET /api/folders`: Vault folders with documents (relative to the vault) and their document counts, for the retrieval scope filter
- `GET /api/tags`: Tags of at least `min_documents` (default 2) documents, most used first
- `GET /api/stats`: Counts of indexed documents, embeddable sections, resolved entities, links, and section embeddings for the active embedding model
- `GET /api/documents/{name}`: Load a specific document
- `GET /api/document?path=...` or `?title=...&from=...`: Original Markdown of an indexed document plus its resolved wikilinks (served from the index, never from disk)
- Documents with a `source` frontmatter attribute (original PDF/EPUB/… file or URL, relative to the Markdown file; Obsidian wikilinks such as `source: "[[book.epub]]"` including `![[...]]`, `|alias` and `#page`/heading suffixes are normalized) carry a resolved `source` object (`name`, `path`|`url`, `exists`, `openable`) in `/api/document`, `/api/search` hits and AI answer citations; md-api only checks the file's existence and never serves it
- `GET /api/entities/{name}`: Load an extracted entity (type + properties)
- `GET /api/backlinks/{name}`: Find documents that link to `{name}`
- `GET /api/impact/{name}`: Recursive impact analysis for an entity
- `GET /api/graph/{name}`: Recursive dependency tree for an entity
- `POST /api/ai/ask`: Grounded AI answer (requires `-ai`); optional `model: {provider, name}` selects the answering model, provider failures return `502` with `error_kind`; `usage` reports prompt/output tokens, context budget use (`context_tokens` / `context_budget`, `context_truncated`) and, for priced cloud models, `estimated_cost`; each source has a `status` (`verified`, `path_only`, `context`), and `citation_check` reports citations of documents that were not in the context (`unverified`, removed from the sources)
- `POST /api/ai/ask/stream`: Server-Sent Events (`text/event-stream`) variant of `/api/ai/ask` streaming `token`, `reset`, `done`, and `error` events; `reset` tells the client to discard the tokens received so far because they were model reasoning (models that ignore `think: false` and end their reasoning with `</think>`)
- `POST /api/ai/models/test`: Connectivity, credential, and latency (`duration_ms`) probe for the selected answer model without vault context
- `GET /api/ai/prompts`: Prompt collection (answer modes and question templates) from `~/.config/md-indexer/prompts.yaml` (see `docs/prompts.example.yaml`), read on every request; `POST /api/ai/ask` and `/api/ai/ask/stream` accept `mode_id` to answer in a mode and `scope` (`{"paths": ["docs/adr/**"], "tags": ["security"]}`) to search only part of the vault; modes can define a scope as well
- `GET /api/ai/gaps/report`: Knowledge gaps of the whole vault, found in the index without an LLM (`?limit=` findings per category, default 50); the desktop app shows them under "Wissenslücken im Vault"
- `POST /api/ai/feedback`: Store the rating of an AI answer (👍/👎 with optional comment) locally
- `POST /api/ai/prompts`: Append a question template (`id`, `label`, `template` with `{{placeholders}}`) to that file; comments and order are kept, an existing `id` returns 409. The desktop app uses it for "Als Vorlage speichern" below the question field
- `GET /api/ai/models`: Local Ollama models (classified as generation/embedding/both from Ollama's capabilities and as local/cloud, with parameter size) plus the configured cloud models, and the default generation/embedding model (requires `-ai`); local models currently loaded in memory carry `loaded: true`; if Ollama is unreachable, only the cloud models are returned together with `local_error`

`md-api` listens on `127.0.0.1` by default and sends no CORS headers, so neither other machines nor web pages in your browser can read the vault through it. Use `-host 0.0.0.0` (or a specific interface address) only if you need network access: there is no authentication, and the server logs a warning. `md-indexer` accepts the same flag; its own HTTP server only answers `/health` (readiness after the initial index), queries go through `md-api`.

_(The exact specification is documented in the included `openapi.yaml` file)._

### 4. md-mcp (Model Context Protocol Server & Antigravity Plugin)

`md-mcp` exposes an indexed vault over the **Model Context Protocol (JSON-RPC 2.0)** for AI agents (Antigravity `agy`, Claude Code, OpenCode). It opens the SQLite index strictly **read-only**, applies secret redaction (`contextbuilder.RedactSecrets`) to all returned vault content, loads `~/.config/md-indexer/ai.yaml` / `./md-ai.yaml` / `MD_AI_*` automatically, and keeps all diagnostic logs on `stderr`.

```bash
# Default: JSON-RPC 2.0 over Stdio (for local agent plugins)
./bin/md-mcp --vault /path/to/obsidian/vault

# Optional: Streamable HTTP (JSON-RPC 2.0 on /mcp + GET /health), bound to 127.0.0.1 by default
./bin/md-mcp --vault /path/to/obsidian/vault --http --host 127.0.0.1 --port 8082
```

**Exposed MCP Tools (all read-only):**

- `vault_stats`: Index counts (documents, sections, entities, links, embeddings) plus optional folder (`include_folders`) and tag (`include_tags`) facets for scope filtering.
- `vault_search`: Fast SQLite FTS5 full-text search (no Ollama required) with redacted snippets.
- `vault_retrieve`: Hybrid GraphRAG retrieval (FTS5 + local vector embeddings + graph) supporting `scope_paths` and `scope_tags`, returning ranked sources and snippets without calling a second LLM.
- `vault_document`: Read an indexed document by `path` or wikilink `title`, with optional `section` heading extraction, `offset`/`max_chars` pagination, and secret redaction.
- `vault_graph`: Traverse `graph` (outgoing dependencies), `impact` (incoming dependents), `backlinks`, `relations`, or `entity` details.
- `vault_ask`: Optional grounded answer generated by the configured local Ollama model (or an explicitly selected cloud provider/model).

**Install as an Antigravity (`agy`) Plugin:**

```bash
make install-agy-plugin VAULT=/path/to/your/vault
```

This builds and installs `md-mcp` into `~/.local/bin/md-mcp` and installs the plugin template from [`plugins/agy/md-vault/`](plugins/agy/md-vault/) into `~/.gemini/config/plugins/md-vault/` (`plugin.json`, `mcp_config.json`, `skills/md-vault/SKILL.md`, `rules/AGENTS.md`). Toggle it anytime with `agy plugin enable md-vault` / `agy plugin disable md-vault`.

### 5. Desktop App (`apps/desktop`)

A Tauri v2 + Angular + Spartan-ng desktop client: pick a vault folder, choose the generation and embedding model, and ask questions. It runs `md-indexer` and `md-api` as local sidecars (bound to `127.0.0.1`) and uses the vault's own database (`<vault>/.md_indexer/`, see "Database Location"); databases from earlier app versions are moved there once. Changing the vault, the embedding model or the `.env` file restarts the sidecars; the answer model is sent with each question (local Ollama models grouped by size, cloud models per provider, see "Cloud LLM Providers"). "geladen" marks local models that answer without a cold start (updated after each answer); "Modelle neu laden" refreshes the list without a restart; a saved model that is no longer available is reported (a missing answer model falls back to md-api's default local model, a missing embedding model is never changed automatically), and without a running Ollama the cloud models stay selectable. Cited sources open in an inline Markdown viewer; wikilinks navigate within the vault, and "Zurück"/"Schließen" return to the unchanged answer. Documents converted from an original file (frontmatter `source`, e.g. `source: "../All_about_Microservices.pdf"`) show that file in parentheses in source lists and search hits, and the viewer links "Originalquelle" to open it with the system's default application (document file types and http(s) URLs only). "Als Markdown exportieren" below an answer saves it with question, metadata, sources and knowledge gaps as a Markdown file (with a warning when the target is inside the open vault, where it would be indexed); "In Zwischenablage kopieren (Markdown)" copies the same text. 👍/👎 below an answer rates it, with an optional comment (see [evaluation](#evaluating-answer-quality-md-ai-eval)). Mermaid code blocks in answers and documents are shown as diagrams (try the mode "Antwort als Mermaid-Diagramm" of `docs/prompts.example.yaml`).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/app-answer-dark.png">
  <img src="docs/img/app-answer.png" width="800" alt="Desktop app: answer with cited sources, knowledge gaps and rating">
</picture>

<details>
<summary>More screenshots: Mermaid diagram, knowledge gap report, document viewer</summary>

<img src="docs/img/app-mermaid.png" width="800" alt="Answer as Mermaid sequence diagram">

<img src="docs/img/app-knowledge-gaps.png" width="800" alt="Knowledge gap report with missing documents, broken links, undecided ADRs and unlinked documents">

<img src="docs/img/app-document.png" width="800" alt="Document viewer with links between notes">

</details>

```bash
make desktop-dev   # build sidecars and start the app in dev mode
make desktop       # build installable bundles
make desktop-launcher  # Linux: install launcher + icon for the current user
make install           # Linux: install all binaries + app into ~/.local/bin, launcher and desktop shortcut
```

On Wayland (e.g. KDE) the window icon comes from a `.desktop` file matching the app_id `md-indexer-desktop`; installed bundles ship one, for dev runs `make desktop-launcher` installs `apps/desktop/src-tauri/md-indexer-desktop.desktop` and the icons into `~/.local/share` (the launcher starts the release binary from `make desktop`).

Prerequisites: Go, Node.js, Rust and the [Tauri system dependencies](https://v2.tauri.app/start/prerequisites/) (on Debian/Ubuntu: `libwebkit2gtk-4.1-dev`, `build-essential`, `libssl-dev`, `libayatana-appindicator3-dev`, `librsvg2-dev`, `libxdo-dev`, `pkg-config`), plus a running Ollama instance. See `apps/desktop/README.md`.

## Example Use Case & Walkthrough

The repository includes a concrete, physically existing sample vault in [`examples/vault/`](examples/vault/) featuring Frontmatter entities, relationships, inline Wikilinks, hashtags, and code blocks:

- [`examples/vault/AuthService.md`](examples/vault/AuthService.md): Service entity declaring relations (`uses: [UserDatabase, TokenSigner]`) and inline Wikilinks.
- [`examples/vault/UserDatabase.md`](examples/vault/UserDatabase.md): Relational database entity referenced by `AuthService`.
- [`examples/vault/TokenSigner.md`](examples/vault/TokenSigner.md): Cryptographic security module implementing `Ed25519` tokens.

### 1. Build All Binaries

```bash
make build search api
```

### 2. Index the Sample Vault

```bash
./bin/md-indexer -dir ./examples/vault -db knowledge.db
```

### 3. Query via CLI Explorer (`md-search`)

**Full-Text Search (FTS5 BM25):**

```bash
./bin/md-search search "Ed25519" -db knowledge.db
```

_Output: Matches `TokenSigner` based on BM25 full-text ranking._

**Impact Analysis (Reverse Dependency Traversal via Recursive CTE):**

```bash
./bin/md-search impact "UserDatabase" -db knowledge.db
```

_Output: Demonstrates that changing `UserDatabase` directly impacts `AuthService`._

**Dependency Tree (Forward Traversal via Recursive CTE):**

```bash
./bin/md-search graph "AuthService" -db knowledge.db
```

_Output: Discovers that `AuthService` depends on `UserDatabase` and `TokenSigner`._

### 4. Query via REST API (`md-api`)

Start the API server:

```bash
./bin/md-api -db knowledge.db -port 8081
```

Query the HTTP endpoints:

```bash
# Retrieve extracted entity details & properties
curl http://localhost:8081/api/entities/AuthService

# Retrieve impact analysis
curl http://localhost:8081/api/impact/UserDatabase

# Retrieve backlinks (notes linking to TokenSigner)
curl http://localhost:8081/api/backlinks/TokenSigner

# Grounded AI Q&A via HTTP (when started with -ai flag: ./bin/md-api -db knowledge.db -ai)
curl -X POST http://localhost:8081/api/ai/ask \
  -H "Content-Type: application/json" \
  -d '{"question": "What components does AuthService connect to?"}'
```

### 5. Grounded AI Assistant (`md-ai`)

`md-ai` provides a grounded AI assistant / RAG layer connected to your local Ollama instance (default: `qwen3:14b`) without modifying your markdown files. Notes only leave the machine if you explicitly choose a cloud model (see below).

#### Cloud LLM Providers

Answers can be generated by cloud models when you choose one explicitly. Retrieval and embeddings (`bge-m3`) always stay local; only redacted excerpts selected for the question are sent to the provider.

| Provider     | `.env` prefix | Protocol                                 |
| ------------ | ------------- | ---------------------------------------- |
| Ollama Cloud | `OLLAMA`      | Ollama `/api/chat` with bearer key       |
| OpenRouter   | `OPENROUTER`  | OpenAI-compatible                        |
| NVIDIA NIM   | `NVIDIA`      | OpenAI-compatible                        |
| Claude       | `CLAUDE`      | Anthropic Messages API (official Go SDK) |
| Gemini       | `GEMINI`      | Google's OpenAI-compatible endpoint      |

Configure them in md_indexer's own `.env` (format of `ai_txt-system`, see `example.env`): `<PROVIDER>_API_KEY`, optional `<PROVIDER>_ENDPOINT`, and the offered models as `<PROVIDER>_LLM_01 …`. A key that is empty, missing or `none` disables the provider. The file is read from `-env-file` / `--env-file`, else `MD_AI_ENV_FILE`, else `~/.config/md-indexer/.env`; values in the process environment win. Keep it private (`chmod 600`); the tools warn otherwise and never log, return or pass keys as arguments.

```bash
cp example.env ~/.config/md-indexer/.env && chmod 600 ~/.config/md-indexer/.env
./bin/md-ai ask "Wie funktioniert die Ingestion Pipeline?" --provider claude -m claude-sonnet-5-5
```

Cloud models use their own budgets (`cloud_max_context_tokens`, `cloud_max_tokens`, `cloud_timeout_seconds`; Claude effort via `claude_effort`, default `medium`). Optional `pricing` (per model, price per 1M input/output tokens, see `md-ai.example.yaml`) adds an estimated cost to the answers of cloud models. Errors (invalid key, rate limit, refusal, truncated answer) are reported per provider; there is never a fallback to another provider or to a local model. For `claude-opus-5-5` / `claude-sonnet-5-5`, Anthropic's server-side refusal fallback is enabled: a declined request may be answered by another Claude model, and the answer always names the model that actually answered. Ollama models tagged `:cloud` (or `…-cloud`) run on Ollama's servers even through the local daemon and are treated as cloud models.

#### Single-Shot Query (`ask`)

```bash
./bin/md-ai ask "What does AuthService depend on and what are the security decisions?" --db knowledge.db
```

_Example Output:_

```text
According to [Doc: examples/vault/AuthService.md#Architecture], AuthService is responsible for authentication and session management. It depends directly on UserDatabase for credential verification and TokenSigner for cryptographic signature generation.

Sources:
- examples/vault/AuthService.md#Architecture
- examples/vault/TokenSigner.md
```

#### JSON Output, Dry-Run Retrieval (`--retrieve-only`), Streaming (`--stream`) & Gap Audit (`gaps`)

```bash
# Structured JSON output (for automation / scripting)
./bin/md-ai ask "What happens if UserDatabase is modified?" --db knowledge.db --json

# Fast retrieval inspection (<50 ms) without calling the LLM
./bin/md-ai ask "What happens if UserDatabase is modified?" --db knowledge.db --retrieve-only

# Stream generated tokens live on CPU
./bin/md-ai ask "How does the authentication flow work?" --db knowledge.db --stream

# Search only part of the vault: folders/globs (vault-relative, *, ?, **) and/or tags
./bin/md-ai ask "Which decisions concern security?" --db knowledge.db --scope-path "docs/adr/**" --scope-tag security

# Also write the answer with question, sources and metadata to a Markdown file (inside the vault only with --out-in-vault)
./bin/md-ai ask "What does AuthService depend on?" --db knowledge.db --out answer.md

# Audit all indexed Service, Component, and Pipeline entities for documentation gaps
./bin/md-ai gaps --db knowledge.db

# Report the knowledge gaps of the whole vault as Markdown (--json for JSON); --with-llm adds suggestions of the model
./bin/md-ai gaps report --db knowledge.db
```

#### Interactive Terminal Session (`chat`)

```bash
./bin/md-ai chat --db knowledge.db
```

_Prompt:_

```text
=== md-ai Interactive Chat ===
Model: qwen3:14b | Database: knowledge.db
Type 'exit', 'quit', or press Ctrl+C to stop.

You > What is the role of TokenSigner?
TokenSigner generates cryptographic access tokens using Ed25519 signatures according to [Doc: examples/vault/TokenSigner.md].

Sources:
- examples/vault/TokenSigner.md

You > What depends on it?
AuthService depends on TokenSigner for token signing according to [Doc: examples/vault/AuthService.md].

Sources:
- examples/vault/AuthService.md
```

#### Evaluating answer quality (`md-ai eval`)

`md-ai eval <cases.yaml>` runs reference questions (expected sources, expected facts as regular expressions, questions the vault cannot answer) for one or more models and modes and prints a summary table: retrieval recall, citation recall/precision, fact coverage, gap handling, unverified citations, errors and time. See `docs/eval.example.yaml` (written for `examples/vault`):

```bash
./bin/md-ai eval docs/eval.example.yaml --vault examples/vault --models qwen3:14b,gemma4:12b --modes none,short --out report.json
./bin/md-ai eval docs/eval.example.yaml --vault examples/vault --retrieval-only          # no LLM, fast
./bin/md-ai eval docs/eval.example.yaml --vault examples/vault --baseline report.json    # exit 1 on regressions (--max-drop, default 5 points)
```

Answers rated in the desktop app can become evaluation cases: good answers contribute their question and cited documents, bad ones only their question. Review the file before use. Ratings are stored per vault in the user data directory (macOS: `~/Library/Application Support/md-indexer/feedback/`), never in the vault, and are not sent anywhere.

```bash
./bin/md-ai feedback list --vault ~/notes                  # --json includes the answers
./bin/md-ai feedback delete 1f2e3d4c5b6a --vault ~/notes
./bin/md-ai feedback export --vault ~/notes > eval.yaml
```

The index is opened read-only. Answers vary between runs (temperature, retrieval ties), so on small case sets use a larger `--max-drop` or compare averages of several runs. Keep evaluation files of private vaults outside the repository.

### 6. Automated Verification

This end-to-end physical use-case is continuously verified by an automated integration test:

```bash
go test -v ./examples
```
