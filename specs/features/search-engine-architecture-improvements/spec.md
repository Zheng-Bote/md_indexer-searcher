# Feature Specification: Search Engine Architecture Improvements

**Status:** Completed

## 1. Feature Intent

Adopt proven local search and RAG production patterns across five areas while preserving all `md-indexer.sdd` invariants (immutable Markdown vault, single-file SQLite database, no CGO, read-only AI layer, `Section.Heading` compatibility):

1. **Citation Hallucination Verification & Multi-Turn Retrieval Context (`internal/ai`):** Filter out hallucinated `[Doc: ...]` citations that do not match any retrieved context block or snippet, and enrich retrieval queries in multi-turn chat sessions with prior user query context.
2. **Two-Stage Change Detection & Scoped Embedding Sync (`internal/service`, `internal/repository`):** Check file `modified_at` (`os.Stat`) and SHA-256 content hash before running Goldmark AST extraction, and skip `EmbedPending` when a single-file index run detects no document changes.
3. **File Watcher Debouncing & Dynamic Subdirectory Registration (`internal/watcher`):** Debounce rapid file system events per path and dynamically add newly created subdirectories to `fsnotify`.
4. **GFM Table Extraction, Section Sub-Chunking with Overlap & Heading Context (`internal/parser`, `internal/service`):** Extract GFM tables into section content, split oversized sections (> 1800 runes) with paragraph/sentence-aware overlap while preserving `Section.Heading` compatibility (`<docID>-<heading>#2`, `#3`, ...), and include hierarchical heading breadcrumbs in embedding context.
5. **Automated Hybrid Retrieval Evaluation Suite (`internal/ai/hybrid`):** Add deterministic `Precision@K`, `Recall@K`, `MRR@K`, and `NDCG@K` benchmarks across all query classes (`fact`, `entity`, `impact`, `architecture`, `exploration`).

## 2. Requirements (EARS Syntax)

1. **Citation Verification:** When the LLM generates `[Doc: <path>#<section>]` citations, `@Assistant` shall retain only citations whose `<path>` matches an actual retrieved snippet or budgeted context block.
2. **Multi-Turn Retrieval Enrichment:** While a conversation `@Session` contains a previous user question, `@Assistant` shall enrich the retrieval query with the previous user question so follow-up questions resolve prior entities, while passing the original question to the prompt and `Answer.Question`.
3. **Two-Stage Change Detection:** When indexing a file without `-force`, `@IndexerService` shall compare the file's modification time (`os.Stat`) against the stored `modified_at` timestamp before reading the file, and verify the SHA-256 content hash before building the Goldmark AST.
4. **Scoped Embedding Trigger:** When `IndexFile` skips an unchanged file, `@IndexerService` shall not trigger `EmbedPending`.
5. **Watcher Debouncing & Subdirectories:** When filesystem events arrive in bursts, `@Watcher` shall coalesce and debounce events per file path before invoking `@IndexerService`, and when a new directory is created inside the vault (excluding skipped paths), `@Watcher` shall register it with `fsnotify` and index its Markdown files.
6. **Table Parsing & Section Sub-Chunking:** When parsing Markdown documents, `@Parser` shall extract GFM table rows into `Section.Content`, track the hierarchical heading breadcrumb path without altering `Section.Heading`, and split sections exceeding `1800` runes into overlapping sub-sections sharing the same `Section.Heading` and numbered IDs (`#2`, `#3`, ...).
7. **Retrieval Quality Metrics:** When `go test ./internal/ai/hybrid/...` runs, the evaluation suite shall verify `Precision@K`, `Recall@K`, `MRR@K`, and `NDCG@K` against minimum quality thresholds across all retrieval query types.

## 3. Scope & Affected Components

* `internal/ai/conversation/session.go`
* `internal/ai/assistant/assistant.go` & `internal/ai/assistant/assistant_test.go`
* `internal/repository/sqlite.go`
* `internal/service/indexer.go`, `internal/service/embedder.go`, `internal/service/indexer_test.go`
* `internal/watcher/watcher.go` & `internal/watcher/watcher_test.go`
* `internal/entities/models.go`
* `internal/parser/markdown.go` & `internal/parser/markdown_test.go`
* `internal/ai/hybrid/eval_test.go`
* `specs/features/search-engine-architecture-improvements/`

## 4. Acceptance Criteria

- [x] Hallucinated LLM citations not present in retrieved blocks/snippets are discarded.
- [x] Follow-up questions in a multi-turn session retrieve context relevant to the previous user turn.
- [x] Unchanged files with matching `modified_at` skip disk reads and AST parsing; unchanged files with updated `mtime` skip AST parsing and database writes; `IndexFile` on unchanged files skips `EmbedPending`.
- [x] File watcher coalesces rapid write bursts and watches newly created subdirectories dynamically.
- [x] GFM tables are extracted into sections; sections > 1800 runes are split with overlap while keeping `Section.Heading` unchanged; heading breadcrumbs enrich section embeddings.
- [x] Retrieval evaluation test suite computes `Precision@K`, `Recall@K`, `MRR@K`, and `NDCG@K` and passes quality gates.
- [x] All unit tests (`go test ./...`) pass.
