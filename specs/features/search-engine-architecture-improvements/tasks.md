# Task Breakdown: Search Engine Architecture Improvements

## Tasks

- [x] **Task 1: Citation Hallucination Verification & Multi-Turn Retrieval Context (`internal/ai`)**
  - Add `LastUserQuery()` to `internal/ai/conversation/session.go`.
  - Enrich retrieval query in `internal/ai/assistant/assistant.go` when a multi-turn session has a prior user query.
  - Filter out hallucinated `[Doc: ...]` citations in `collectSources` that do not match any retrieved snippet or context block.
  - Add unit tests in `internal/ai/assistant/assistant_test.go`.

- [x] **Task 2: Two-Stage Change Detection & Scoped Embedding Trigger (`internal/service`, `internal/repository`, `internal/parser`)**
  - Scan `modified_at` in `SQLiteRepository.GetDocumentByPath`.
  - Split `ParseFile` / `ParseContent` in `internal/parser/markdown.go` so `indexFile` can prefilter by `os.Stat` `ModTime` (Stage 1) and SHA-256 content hash (Stage 2) before AST extraction.
  - Skip `embedPending` in `IndexFile` when a single file is unchanged.
  - Add unit tests in `internal/service/indexer_test.go`.

- [x] **Task 3: File Watcher Debouncing & Dynamic Subdirectories (`internal/watcher`)**
  - Add per-path event debouncing and coalescing to `Watcher` in `internal/watcher/watcher.go`.
  - Dynamically watch newly created subdirectories and index Markdown files inside them.
  - Add unit tests in `internal/watcher/watcher_test.go`.

- [x] **Task 4: GFM Table Extraction, Section Sub-Chunking with Overlap & Heading Breadcrumbs (`internal/parser`, `internal/service`, `internal/repository`)**
  - Enable `extension.Table` in `internal/parser/markdown.go` and extract table rows, links, and tags into `Section.Content`.
  - Split sections exceeding `1800` runes with `200`-rune overlap at natural boundaries while keeping `Section.Heading` unchanged and assigning `<docID>-<heading>#2`, `#3`, ... IDs.
  - Build hierarchical heading breadcrumbs (`H1 > H2 > H3`) from section levels for embedding context in `internal/repository/sqlite.go` and `internal/service/embedder.go`.
  - Add unit tests in `internal/parser/markdown_test.go` and `internal/service/embedder_test.go`.

- [x] **Task 5: Automated Hybrid Retrieval Evaluation Suite (`internal/ai/hybrid`)**
  - Create `internal/ai/hybrid/eval_test.go` implementing `Precision@K`, `Recall@K`, `MRR@K`, and `NDCG@K` across all query classes.

- [x] **Task 6: Verification & SpecDD Convergence**
  - Run `go test ./...` and verify all tests pass.
  - Update task checklists in `specs/features/search-engine-architecture-improvements/`.
