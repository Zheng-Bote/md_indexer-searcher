# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Indexes for large vaults, created only by md-indexer (`#106`, rest of `#109`):** md-indexer now creates `idx_sections_document` (`sections(document_id)`) and `idx_section_embeddings_model_created` (`section_embeddings(model, created_at)`) at startup (`Repository.EnsureIndexes`, `CREATE INDEX IF NOT EXISTS`, no re-indexing needed; ~0.6 s once on a vault of 860 books). md-api and md-ai never create them and keep working on indexes without them, as `md-indexer.sdd` now states. On the eBooks vault (287,000 sections, 183,000 embeddings): embedding count and newest timestamp for the vector cache 247 → 15 ms, section selection of the graph expansion 153 → 9 ms, `md-ai eval --retrieval-only` over 9 questions 9.0 → 2.6 s. Re-indexing a document also no longer scans all sections to delete its old ones.
- **Evaluation harness `md-ai eval` (`#72`):** Runs the cases of an evaluation file (`expect_sources`, `expect_facts` as regular expressions, `expect_gap`, optional `mode_id`; example in `docs/eval.example.yaml` for `examples/vault`) for a matrix of `--models` and `--modes` and prints a summary table (retrieval recall, citation recall and precision, fact coverage, gap accuracy, unverified citations, errors, time) plus missing facts per case. `--out` writes the full JSON report, `--retrieval-only` measures retrieval without an LLM, and `--baseline` compares with an earlier report and exits non-zero when a metric drops by more than `--max-drop` (default 5 points). Provider errors are recorded per case and the run continues; the index is opened read-only.
- **Fast vector retrieval for large vaults (`#97`):** The vector cache is updated incrementally while md-indexer adds or re-embeds sections (only rows since the last load, read in one consistent read transaction) and rebuilt only when embeddings were removed; vectors are normalized once at load, and scoring uses float32 dot products in parallel across CPU cores with a bounded top-k heap. On a book vault with 116,000 embeddings (M1 Max) scoring dropped from ~155 ms to ~13 ms, and follow-up questions during indexing load in ~360 ms instead of a full ~1.1 s reload; with an unchanged index the cache is reused (0 ms). The retrieval plan reports `vector_timings` (`embed_ms`, `load_ms`, `score_ms`, `vectors`, `cache`). Embeddings of removed sections no longer need a join at load time; the search widens until enough live sections are found.
- **Prompt selection in the desktop app (`#68`):** Above the question field, a "Modus" dropdown ("Standard" plus all modes of the prompt collection) and a "Vorlage" dropdown offer the presets of `GET /api/ai/prompts`. The selected mode is sent as `mode_id` and remembered per vault until the app closes; a template shows one field per placeholder, keeps "In Frage übernehmen" disabled until all are filled (empty fields marked), and puts the completed question into the question field for review. Without a collection the controls stay hidden.
- **Prompt collection: answer modes and question templates (`#67`):** A user-maintained `~/.config/md-indexer/prompts.yaml` (`prompts_file`, `--prompts-file`; example in `docs/prompts.example.yaml`) defines *modes* (instructions appended to the system prompt, e.g. "ADR kritisch prüfen", "Antwort als Tabelle") and *question templates* with `{{placeholders}}`. `GET /api/ai/prompts` lists them (the file is read on every request, invalid entries are skipped and reported), `/api/ai/ask` and `/api/ai/ask/stream` accept `mode_id` (unknown ids return 400). Mode instructions are only appended after the grounding rules and the automatic intent note, which they cannot override. `md-ai --mode <id>` answers in a mode, `md-ai prompts` lists the collection. Only a global file for now (no per-vault prompts).
- **Hardware- and model-aware context budget (`#84`):** The desktop app computes the context budget of a local answer model from host hardware (Apple Silicon or CPU, RAM) and the model (parameter size, active parameters of mixture-of-experts models, context window) so that reading the prompt takes about 45 s, based on the M1 Max/CPU measurements in `docs/benchmarks/context-budget.md` (e.g. qwen3:14b 7,000, gemma4:12b 9,000, qwen3:30b-a3b-instruct 16,000 tokens on an M1 Max; 2,000 on CPU). It is shown below the answer model ("Kontext-Budget: … (automatisch für dieses System)") and sent with each question as `max_context_tokens`. A `max_context_tokens` set explicitly (config file, `MD_AI_MAX_CONTEXT_TOKENS`, `-max-context-tokens`) always wins and is shown as "fest aus ai.yaml"; cloud models keep `cloud_max_context_tokens`. `GET /api/ai/models` reports `context_length` and expert counts per local model and the budgets in `active`. `md-api -max-context-tokens` now only overrides the config files when given explicitly. `md-ai.example.yaml` no longer sets `max_context_tokens`.
- **Focus documents for complete retrieval (`#88`):** The hybrid retriever picks up to two documents the question is clearly about (title shares the most query terms; ADR titles first for architecture/ADR questions) and adds their outline (all headings) and remaining sections after the top hits, so list and overview questions get the whole document instead of fragments. Beside focus documents, weak sections of other documents are dropped (below 30% of the best fused score, or found by only one of full-text and vector search). The architecture plan walks the graph to depth 2 instead of 4. `plan` reports `focus_documents` and `filtered`. On a real vault, questions that failed for every model (a 10-item list, an architecture document) are now answered completely.
- **Token usage, context budget and cost per AI answer (`#75`):** Generated answers include `usage` (`prompt_tokens`, `output_tokens`, `context_tokens`, `context_budget`, `context_truncated`, `dropped_blocks`, and `estimated: true` when the provider reported no counts) in `/api/ai/ask` and the `done` event of `/api/ai/ask/stream`. Cloud models listed in the new `pricing` config (price per 1M input/output tokens, ISO currency, default USD) also report `estimated_cost`; local models never show a cost. The desktop app shows one line below the answer (e.g. `3,1k → 420 Tokens · Kontext 78 %`, plus `(gekürzt, N Treffer weggelassen)` and `~0,0042 $` when applicable), and `md-ai` prints the same as a `Usage:` line.
- **Citation check against the retrieval context (`#74`):** Every AI answer source carries a `status` (`verified`: cited and delivered, `path_only`: cited document delivered but not the cited section, `context`: delivered but not cited), and generated answers include `citation_check` (`verified`, `path_only`, `context`, `unverified`) in `/api/ai/ask` and the `done` event of `/api/ai/ask/stream`. Citations are matched tolerantly (case, `./`, trailing slashes, unique relative path suffix, heading slugs) via `internal/ai/citations.Context`. Citations of documents that were not delivered stay out of the sources as before, but are now listed in `citation_check.unverified`; the desktop app shows them as a warning and marks uncited and section-less sources, and `md-ai` prints the same markers and warning.
- **Original source file from frontmatter `source` (`#78`):** Documents converted from an original file declare it via the `source` frontmatter attribute (e.g. `source: "../All_about_Microservices.pdf"`). `internal/docsource` resolves it relative to the Markdown file (targets outside the vault allowed, http(s) URLs passed through, quotes left inside the value by Obsidian's property editor stripped) and checks existence and file type without reading the file. `GET /api/document`, `GET /api/search` hits and AI answer citations (`/api/ai/ask`, `/api/ai/ask/stream`) carry a `source` object (`raw`, `name`, `path`|`url`, `exists`, `openable`). The desktop app shows the original file name in parentheses in answer sources and search hits (`nicht gefunden` when missing), and `DocumentViewer` links "Originalquelle" to open it with the OS default application via the Tauri command `open_source`, which re-checks the file type allowlist and never opens executables. `md-ai` and `md-search` print the original source in parentheses.

### Fixed
- **Graph expansion took minutes on vaults of whole books (`#109`):** Entity relations were resolved to documents with `OR` joins that no index serves, so SQLite nested scans over relations, entities and documents; on a vault of 860 books, one question did not finish within 10 minutes (237 s for a single seed document). Relations are now resolved in Go from three narrow reads (document titles, entities with their defining documents, relations; names compared ASCII case-insensitively like `NOCASE`), once per expansion; the edges are identical to the previous join (checked on a real vault and in a test against the old query). The sections of reached documents are limited per document inside SQLite, so whole-book text no longer reaches Go. On the eBooks vault a graph expansion now takes ~0.5 s, mostly a scan of `sections`, which has no index on `document_id` yet (pending the schema decision in #106). The retrieval plan reports `graph_ms`.
- **Answers switched to English over English context (`#98`):** The language of the question (German or English, detected from function words, umlauts and ß) is now named explicitly in the system prompt ("Write the whole answer in German, even if the context is in another language; keep quotes, code and technical terms unchanged"). Questions that are too short or mixed keep the general rule only. Verified with a German CMake question over English books, which was previously answered in English.
- **Selected vault was not identifiable (`#80`):** The vault picker showed only the truncated beginning of the path (e.g. `/Volumes/1TB_NVME/Documen…`), so vaults in the same parent folder could not be told apart, and the native tooltip did not work in the Tauri WebView. It now shows the vault folder name in bold and the full path wrapped below it, readable without hovering and by screen readers.
- **Citations by document title and with several sections (`#99`):** A citation path that matches no delivered path is also matched against the file names of delivered documents without extension (models cite book titles), and a cited section listing several sections (`Chapter 1, Chapter 4`) is verified part by part, each delivered part becoming its own source. Headings that contain commas still match as a whole first.
- **Large focus documents emptied the context (`#95`):** With whole books as notes (thousands of sections), the outline of a focus document was larger than the whole budget, and the context builder stopped at the first block that did not fit, so the model received no vault content. Blocks that do not fit are now skipped instead; outlines are deduplicated and capped (top heading levels first, ~120 lines / 3 KB); documents with more than 40 sections contribute only the sections around their hits instead of everything from the preface on.
- **Numbered citations (`#91`):** `[Source: N]`, `[Source N]`, `[Source [N]]` and `[Doc: N#<section>]`, which models copy from the context block labels (`--- Source [N]: <path> ---`), now resolve to the N-th context block and are verified like path citations; out-of-range numbers are reported as `unverified`.
- **Model reasoning stripped from answers (`#87`):** Some models ignore `think: false` and emit their reasoning as answer text, ending it with `</think>` (observed with `qwen3:30b-a3b`). Answers now contain only the text after the reasoning, citations and gaps are taken from it, and an answer that consists only of reasoning (or, for a model known to reason, reasoning cut off at `max_tokens`) is reported as `truncated`. While streaming, a leading `<think>` block is withheld; if `</think>` shows up later, `/api/ai/ask/stream` sends a new `reset` event (the desktop app clears its preview, `md-ai --stream` prints a notice), and the model is remembered so that its reasoning is withheld from the start for the next questions.
- **Citations in the context label form (`#86`):** `[Doc: <path> > <section>]`, the form models copy from the context block labels (`Document: <path> > <section>`), is now parsed like `[Doc: <path>#<section>]`. Previously such correct citations were reported as `unverified`; in a comparison of four local models all 15 "unverified" citations were of this form.

## [v0.7.0] - 2026-11-29

### Added
- **Two-stage file change detection & scoped embedding trigger (`internal/service`, `internal/repository`, `internal/parser`):** `IndexerService` now prefilters files by `os.Stat` modification time (`modified_at`) before reading from disk (Stage 1) and checks the SHA-256 content hash before running Goldmark AST extraction (Stage 2). Single-file indexing (`IndexFile`) skips `EmbedPending` when a file is unchanged.
- **File watcher debouncing & dynamic subdirectory registration (`internal/watcher`):** `Watcher` coalesces rapid filesystem event bursts per file path within a configurable debounce window (`150 ms` default) before invoking the indexer, and dynamically registers newly created subdirectories at runtime with `fsnotify`.
- **GFM table extraction, overlapping section sub-chunking & hierarchical heading breadcrumbs (`internal/parser`, `internal/repository`):** Enabled `goldmark` GFM table parsing (`extension.Table`) so table rows, wikilinks, and hashtags are captured in `Section.Content`. Oversized sections exceeding `1800` runes are automatically split at paragraph/sentence boundaries with `200`-rune overlap while preserving `Section.Heading` compatibility (`<docID>-<heading>#2`, `#3`, …). `EmbeddableSections` reconstructs hierarchical heading breadcrumbs (`H1 > H2 > H3`) for section embeddings without schema changes.
- **Automated hybrid retrieval evaluation suite (`internal/ai/hybrid/eval_test.go`):** Added deterministic `Precision@K`, `Recall@K`, `MRR@K`, and `NDCG@K` quality benchmarks across all query classes (`fact`, `entity`, `impact`, `architecture`, `exploration`).

### Fixed
- **Citation hallucination filtering & multi-turn retrieval context (`internal/ai/assistant`, `internal/ai/conversation`):** `collectSources` now validates `[Doc: <path>#<section>]` citations emitted by the LLM against the retrieved snippets and budgeted context blocks, discarding hallucinated file paths. In multi-turn chat sessions (`Session.LastUserQuery`), follow-up questions enrich the retrieval query with the previous user question while keeping the original question for prompt formatting and `Answer.Question`.

## [v0.6.0] - 2026-11-28

### Added
- **App version & GitHub release update check (`#46`):** The desktop app header displays the running version (`v0.6.0`) and asynchronously checks `https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest` once on startup via its HTTP web redirect (avoiding `api.github.com` rate limits). When a newer release is available, a clickable badge (`Neuere Version vX.Y.Z verfügbar`) opens the release page in the system default browser.
- **Manual indexing control & pre-index model discovery (`#47`, `#50`):** `md-api -allow-unindexed` starts in in-memory discovery mode when no vault index exists yet (`"indexed": false` on `/health`), so models can be discovered and chosen immediately on app start. Selecting an unindexed vault enters the `Nicht indexiert` state without auto-starting `md-indexer`; users trigger indexing explicitly via **"Vault indexieren"** (or **"Neu indexieren"**). Changing the embedding model on an indexed vault automatically triggers re-indexing for missing embeddings.
- **Answer model connectivity & latency test (`#48`, `#51`):** Added `POST /api/ai/models/test` (`Assistant.TestModel`) and a **"Modell testen"** button beneath the answer model selector that sends a minimal ping prompt without vault context and reports response latency (`OK (<ms> ms)`) or classified provider errors.
- **Hardware-aware model recommendations (`#49`, `#52`):** Added Tauri `system_info` hardware inspection (total RAM in GiB, CPU cores, OS, architecture) and clickable recommendation badges beneath the answer model (`Lokal` / `Cloud`) and embedding model selectors tailored for Markdown/text Q&A.
- **Live indexing & embedding progress bar (`#54`, `#59`):** `md-indexer` reports structured file and section-embedding progress (`done` / `total`), which the Tauri sidecar manager forwards to the frontend to render a live progress bar with percentage in `BackendNotice`.
- **Vault statistics & embedding coverage indicator (`#55`, `#60`):** Added `GET /api/stats` and a compact summary under the vault picker (`<N> Notizen · <M> Entitäten · <E>/<S> Embeddings`) with a hint when embeddings are incomplete for the selected embedding model.
- **SSE token streaming & request cancellation (`#56`, `#61`):** Added `POST /api/ai/ask/stream` (`text/event-stream`) and live incremental Markdown preview in `AskPanel` together with an **"Abbrechen"** button (`AbortController`).
- **Fast FTS note search & backlinks browser (`#57`, `#62`):** Added `SearchPanel` for instant SQLite FTS5 note search (`GET /api/search?q=`) without calling an LLM, opening results directly in `DocumentViewer` with clickable incoming backlinks (`GET /api/backlinks/{title}`).

### Changed
- **SpecDD 1.5 alignment (`#53`, `#58`):** Converted `md-indexer.sdd` to canonical line-oriented SpecDD 1.5 syntax and added `apps/desktop/desktop.sdd`.

### Fixed
- **FTS search result paths & resilient batch embeddings (`#63`, `#64`):** `SQLiteRepository.Search` now joins `documents.path` so search hits open directly in `DocumentViewer`. `SearchRepository.Stats` counts only non-empty embeddable sections and matches implicit `:latest` tags. `EmbeddingService.EmbedPending` falls back to per-section embedding when a batch fails, `md-indexer` loads `ai.yaml` / `MD_AI_OLLAMA_HOST`, `build.rs` watches `src-tauri/binaries`, and streaming LLM requests disable the fixed `http.Client.Timeout` so long streams (>2 min) complete without aborting.

## [v0.5.0] - 2026-10-24

### Added
- **Desktop launcher (Linux):** `apps/desktop/src-tauri/md-indexer-desktop.desktop` and `make desktop-launcher`, which installs it with the icons into `~/.local/share`, so Wayland compositors (e.g. KWin) show the app icon for dev runs too.
- **Model kinds from Ollama capabilities (`#38`):** Local models are classified as generation or embedding model from the `capabilities` reported by Ollama's `/api/show` (cached per name and digest, max. 4 parallel lookups, 5 s timeout); older Ollama versions fall back to the name/family rules. Models with both capabilities get `kind: both` and are offered in both desktop selectors.
- **Loaded models (`#37`):** `GET /api/ai/models` marks local models Ollama currently holds in memory (`loaded`, from `/api/ps`; ignored if that call fails). The desktop selectors show "geladen" next to them and reload the list in the background after each answer.
- **Desktop model reload (`#36`):** "Modelle neu laden" reloads the model list without restarting the sidecars (e.g. after `ollama pull`).

### Changed
- **Desktop app icon:** New icon (Markdown page with a magnifier over a knowledge graph) replaces the Tauri default; source `apps/desktop/src-tauri/icons/app-icon.svg`, platform icons and `favicon.ico` generated with `npx tauri icon`.
- **Model discovery without Ollama (`#36`):** `GET /api/ai/models` returns the cloud models with `local_error` (HTTP 200) when the local Ollama daemon is unreachable, instead of failing with 502; the desktop app shows "Ollama nicht erreichbar" and keeps the cloud models selectable.
- **Missing saved models (`#36`):** The desktop app checks the saved models whenever the list is loaded. A missing answer model is replaced by md-api's default local model (never a cloud model) with a persistent notice; if that is missing too, asking is disabled until a model is selected. A missing embedding model is only reported (`ollama pull …`), never changed automatically. Ollama names match with an implicit `:latest` tag.

### Fixed
- **Desktop icon in dev builds:** `build.rs` reruns when `icons/` changes, so a new icon is embedded without a clean build.

## [v0.4.0] - 2026-10-18

### Added
- **Cloud LLM providers (`#24`):** Answers can be generated by Ollama Cloud, OpenRouter, NVIDIA NIM (OpenAI-compatible), Claude (Anthropic Messages API via `anthropic-sdk-go`, streaming, configurable effort, server-side refusal fallback for Opus/Sonnet 5.5 with the answering model reported) and Gemini (Google's OpenAI-compatible endpoint). Providers are configured in md_indexer's own `.env` (`example.env`; `<PROVIDER>_API_KEY` / `_ENDPOINT` / `_LLM_xx`, `none` disables, process environment wins, permission warning). Cloud models get their own context/output budgets and timeout. Retrieval and embeddings stay local; provider errors are classified (`auth`, `rate_limit`, `refusal`, `truncated`, `timeout`, `unavailable`) and never fall back to another provider or a local model.
- **Per-request model selection (`#24`):** `POST /api/ai/ask` accepts `model: {provider, name}`; answers carry `provider` and `locality`. `GET /api/ai/models` classifies local Ollama models (generation/embedding, local/cloud for `:cloud` models, parameter size) and appends the configured cloud models. `md-api -env-file`, `md-ai --env-file --provider`.
- **Desktop model selection (`#24`):** grouped answer-model list (local by size, cloud per provider), embedding list without generation models, `.env` path setting, consent before the first question to each cloud provider per app run, "Lokal"/"Cloud · <Provider>" badge and specific error messages. Changing the answer model no longer restarts the sidecars.
- **Desktop document viewer (`#22`):** Cited sources open as rendered Markdown in an overlay above the answer, scrolled to the cited section. Resolvable wikilinks navigate to other documents of the current vault with a back history; "Schließen"/`Esc` returns to the unchanged answer. Frontmatter is hidden, rendered HTML is sanitized; external links, images and embeds are shown as text.
- **`GET /api/document` (`md-api`, `#22`):** Returns an indexed document's original Markdown and its resolved outgoing wikilinks, by `path` or by `title` (case-insensitive; same folder as `from`, then shortest path, then alphabetical). Served from the index only; non-indexed paths return `404`.
- **Raw Markdown in the index (`#22`):** `md-indexer` stores each note's original Markdown in `documents.markdown`. Existing databases are migrated automatically; unchanged notes without stored Markdown are re-parsed once while keeping their section embeddings.

### Changed
- **Vault-local index database (`#23`):** The index now lives in `<vault>/.md_indexer/md_indexer.db` by default for all tools and the desktop app, with a `.gitignore` (`*`) in that folder. If the vault is not writable, `md-indexer` falls back to `<user data dir>/md-indexer/vaults/<hash>.db`. `md-api -vault`, `md-search --vault` and `md-ai --vault` (default: current directory) find the existing database and fail with a clear message instead of creating an empty one. The desktop app passes only the vault; its previous databases are moved into the vault once via the new `md-indexer -migrate-from` flag, embeddings included.
- **Breaking (CLI defaults):** `-db` / `--db` no longer default to `index.db` (`md-indexer`, `md-api`, `md-search`) or `knowledge.db` (`md-ai`). Existing databases are not migrated automatically; pass `-db index.db` to keep using one, or re-index. `md-ai.example.yaml` no longer sets `db_path`.
- **Desktop tests:** `ApiClient` receives its HTTP transport via the `HTTP_FETCH` injection token, so specs stub it through DI instead of module-mocking `@tauri-apps/plugin-http` (which became order-dependent with multiple spec files).

### Removed
- **`md-indexer` HTTP routes `/documents` and `/search` (`#31`):** they were unused and bypassed the search engine layer; `md-indexer` now only serves `/health`. Use `md-api` (`/api/search`, `/api/document`) instead.

### Fixed
- **Duplicate notes and repeated headings (`#29`):** Document IDs are now derived from the vault-relative path instead of the content hash, so notes with identical content (e.g. untouched notes from the same template) are all indexed and no longer overwrite or delete each other; renames and moves work in any watcher event order. A heading that occurs more than once in a note now gets its own section (`#2`, `#3`, …) instead of being dropped. `UpsertDocument` / `RemoveDocument` roll back on any failing statement and the indexer logs the file instead of committing a partial document. Existing indexes are migrated on the next `md-indexer` run; section embeddings are re-keyed, so only previously dropped sections are embedded (test vault: 3,980 embeddings kept, 275 new).
- **Desktop app (`#21`):** Submitting a new question now clears the previous answer, its sources and duration immediately, so a stale answer is no longer shown while the next one is generated or after a failed request.

### Security
- **Loopback by default, no wildcard CORS (`#31`):** `md-api` and `md-indexer` listen on `127.0.0.1` unless `-host` is given; a non-loopback `-host` (including `0.0.0.0` and an empty value) logs a warning that the API is reachable without authentication. `md-api` no longer sends `Access-Control-Allow-Origin: *`, so web pages in the browser cannot read the local API. Listen addresses are built with `net.JoinHostPort` (IPv6 literals work). **Behaviour change:** remote access now requires an explicit `-host 0.0.0.0`; the `Dockerfile` passes it for `md-api`.

## [v0.3.0] - 2026-10-17

### Added
- **Hybrid GraphRAG Retriever (`internal/ai/hybrid`, `#14`, `#15`, `#17`):**
  - Added query-type planner (`fact`, `entity`, `impact`, `architecture`, `exploration`) and German intent classification patterns.
  - Added section-level FTS5 virtual table (`fts_sections`) with automatic migration backfill, stopword filtering (DE/EN), and column weights (`title: 1.0`, `heading: 0.8`, `tags: 0.7`, `content: 0.5`, `metadata: 0.4`).
  - Added local Ollama vector embeddings (`internal/embedding`, `section_embeddings` table, incremental embedding in `md-indexer -embed-model`, brute-force cosine similarity in `VectorRetriever` with default `bge-m3`).
  - Added weighted BFS graph expansion over `entity_relations` (bidirectional), wikilinks, and shared tags (`2–10` notes) with explicit multi-hop `ReasoningChain`s.
  - Added plan-aware Reciprocal Rank Fusion (`Weights.ForPlan`) boosting graph contributions on `impact` and `architecture` plans.
  - Added `ArchitectureContext` synthesis for architecture questions, retrieval-time structured `KnowledgeGap{Entity, Reason}` detection, deterministic source attribution from budgeted context blocks, and exposed `Answer.Plan` debug info.
- **Context Compression & Safety (`internal/ai/contextbuilder`):**
  - Added Jaccard near-duplicate section filtering ($\ge 0.80$), score-preserving priority sorting, conservative `~3 bytes/token` estimation, and automatic secret redaction (`*_API_KEY`, `*_SECRET`, `*_TOKEN`, `sk-...`, Bearer tokens).
- **Configuration & Documentation:**
  - Added YAML configuration loading (`~/.config/md-indexer/ai.yaml`, `./md-ai.yaml`, `--config` / `MD_AI_CONFIG`), full `MD_AI_*` environment variable support in `md-api`, `md-ai.example.yaml`, and `docs/Hybrid_GraphRAG_DE.md`.
- **Indexer Data Quality & Retrieval Performance:**
  - Added explicit `entities.document_id` column (with automatic migration backfill and fallback to `documents.title`), case-insensitive title and entity resolution (`COLLATE NOCASE`), German stem/prefix matching in FTS5 (`stemTerm`), and an automatically invalidated in-memory vector cache in `SQLiteVectors`.
  - Added `-force` flag to `md-indexer` (`IndexerService.WithForce`) to re-parse all Markdown files and purge stale/excluded paths (`_templates_`, `.obsidian`) from `knowledge.db` while preserving existing `section_embeddings`.
  - Normalized Obsidian wikilink targets (`[[Note|Alias]]`, `[[Note#Heading]]`) in inline links and frontmatter relations, excluded code blocks and inline code spans from link/tag extraction, skipped `_templates_` and hidden folders during indexing/watching, populated the `metadata` table, and added full cascade cleanup in `RemoveDocument`.
- **CLI Retrieval Ergonomics (`cmd/md-ai`, `#18`):**
  - Added `md-ai ask --retrieve-only` dry-run mode to inspect query plans, budgeted context sources, reasoning chains, architecture summaries, and knowledge gaps in `<50 ms` without calling Ollama.
  - Added `md-ai gaps` subcommand (`AuditEntityGaps`) to audit all indexed entities in `knowledge.db` for missing descriptions, missing ADR links/relations, and missing API sections.
  - Added `--stream` token streaming (`StreamingLLMProvider` / `OllamaProvider.GenerateStream`) for `md-ai ask` and `md-ai chat`.
- **Desktop App (`apps/desktop`, `#19`):**
  - Added a Tauri v2 + Angular 22 + Spartan-ng desktop client with vault selection (native folder dialog), generation/embedding model selection, and grounded Q&A rendering (sanitized Markdown, sources, knowledge gaps, live timer and response time).
  - The app runs `md-indexer` and `md-api` as sidecars on `127.0.0.1` with one database per vault; changing the vault or a model restarts them. Settings are restored on start.
  - Added `make desktop-sidecars`, `make desktop-dev` and `make desktop`.
- **Model Listing (`md-api`):** Added `GET /api/ai/models` (`provider.ModelLister`, `OllamaProvider.ListModels`) returning installed Ollama models and the active models (`501` without `-ai`, `502` when Ollama is unreachable).
- **Bind Address:** Added `-host` flag to `md-indexer` and `md-api` (e.g. `127.0.0.1`); the default still listens on all interfaces.

### Changed
- **SQLite Concurrency:** File databases are opened with `journal_mode=WAL` and `busy_timeout=5000` so `md-indexer` and `md-api` can share one database. WAL mode persists in the database file (`-wal`/`-shm` files appear next to it).
- **Ollama & Model Defaults (`#12`, `#13`, `#16`):**
  - Aligned classic and hybrid retrievers with the real indexer SQLite schema (`entity_properties`, `documents.title` link resolution).
  - Changed default LLM model to `qwen3:14b`, lowered default `max_context_tokens` to `4000` for responsive local CPU inference, configured dynamic `num_ctx` window sizing, disabled `think` mode for non-thinking calls, and required answering in the language of the user's question.

## [v0.2.0] - 2026-10-11

### Added
- **Local Grounded AI Assistant & RAG Layer (`cmd/md-ai`):**
  - Added new standalone binary `cmd/md-ai` providing grounded question answering over Markdown notes indexed in SQLite `knowledge.db`.
  - Added native Ollama LLM provider (`internal/ai/provider`) defaulting to `gemma3:1b` with configurable temperature, token limits, and deterministic mock providers for testing.
  - Implemented Intent Classifier (`internal/ai/classifier`) supporting `Search`, `Entity`, `Relationship`, `ADR`, `Impact`, `Summary`, `Compare`, and `KnowledgeGap`.
  - Implemented multi-strategy Knowledge Retriever (`internal/ai/retriever`) combining FTS5 BM25 search, entity lookups, entity relations, and recursive SQLite BFS graph neighborhood queries (`graph_depth: 3`).
  - Added Context Builder (`internal/ai/contextbuilder`) enforcing strict token budgeting (default 16,000 tokens) with priority ordering (Entity > Doc > ADR > Graph > FTS).
  - Enforced strict anti-hallucination prompt templates (`internal/ai/prompt`), inline citation extraction (`internal/ai/citations`), and knowledge gap detection (`internal/ai/gaps`).
  - Added interactive multi-turn chat REPL session manager (`internal/ai/conversation`).
  - Integrated optional AI Q&A endpoint into `md-api` (`POST /api/ai/ask`) enabled via `-ai` flag or `MD_API_ENABLE_AI=true`.
  - Provided comprehensive in-memory test coverage (>81%–100%) across all `internal/ai/...` subpackages while leaving existing components (`cmd/md-indexer`, `cmd/md-search`, `cmd/md-api`) untouched.

- **Comprehensive Test Suite & In-Memory SQLite Coverage >80% (#3):**
  - Established in-memory SQLite (`:memory:`) test architecture for repository, search repo, graph engine, and search engine facade.
  - Added recursive CTE graph traversal tests covering `DependencyTree`, `ImpactAnalysis`, and `ShortestPath` (BFS).
  - Added HTTP API integration tests using `net/http/httptest` covering all REST routes (`/health`, `/api/search`, `/api/documents`, `/api/entities`, `/api/backlinks`, `/api/impact`, `/api/graph`).
  - Added unit tests for `IndexerService` (crawl, hash comparison, update, removal) and `Watcher` lifecycle.
  - Exceeded 80% statement test coverage across all core `internal` packages (`api/rest` 93.5%, `graph` 92.6%, `service` 90.5%, `parser` 88.4%, `search` 85.0%, `repository` 83.3%).
  - Reconciled Apache-2.0 SPDX licensing headers across all source files.
- **Comprehensive Section Content Extraction in AST Walker (#2):**
  - Implemented dynamic `Overview` section initialization for introductory lead content appearing before the first heading.
  - Added full line extraction for fenced code blocks (`ast.FencedCodeBlock`), indented code blocks (`ast.CodeBlock`), and list items (`ast.TextBlock`).
  - Unified section and document content aggregation with real newlines for improved SQLite FTS5 search indexing.
  - Added unit tests covering lead sections, code blocks, lists, and wikilinks inside list items.
- **Robust Entity Extraction & Relation Linking (#1):**
  - Enhanced AST parser to extract inline `[[Wikilinks]]` and `#hashtags` anywhere in Markdown body text (paragraphs, headings, list items).
  - Automatically mapped inline Wikilinks to `LINKS_TO` entity relations when the document is an Entity.
  - Implemented forward reference resilience in SQLite `UpsertDocument` with `unresolved` stub entities, ensuring relational foreign keys are satisfied without race conditions or insertion failures.
  - Persisted document tags into `document_tags` relational table.
  - Added table-driven parser tests and in-memory SQLite repository tests.
  - Added Apache-2.0 SPDX headers to parser and repository modules.

## [v0.1.0] - 2026-10-08

### Added
- **Core Architecture:** Etablished Clean Architecture with a strict CQRS separation (Write-path via `md-indexer`, Read-path via `md-search` and `md-api`).
- **Markdown Indexing:** `md-indexer` uses a file watcher (`fsnotify`) and SHA256 hashing for incremental indexing of Markdown files.
- **SQLite & FTS5:** Integrated SQLite as a disposable, materialized view. Full-Text Search (FTS5) using BM25 ranking.
- **Entity Extraction:** Parser automatically identifies entities from Frontmatter (`type` keyword) and parses list properties (e.g., `uses`, `affects`) into graph relations.
- **Section Content Extraction:** The AST parser now aggregates the full text of each section, enabling deep content search via FTS5.
- **Recursive Graph Engine:** Implemented `WITH RECURSIVE` Common Table Expressions (CTEs) in SQLite for fast, deep graph traversals (`ImpactAnalysis`, `DependencyTree`) without N+1 query problems in Go.
- **CLI & REST API:** Fully functional CLI Explorer (`md-search`) and REST API (`md-api`) exposing search, document details, entity relations, and impact analysis.
- **Agentic Workflow:** Established `SpecDD` and GitHub Spec-Kit conventions in `docs/` for safe, iterative AI-driven feature development.
