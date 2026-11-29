# Architecture Plan: Search Engine Architecture Improvements

## 1. Architectural Alignment (`md-indexer.sdd`)

* **Immutable Source of Truth:** All improvements operate strictly read-only on vault Markdown files.
* **Single SQLite Index:** No external databases or schema-breaking changes; `Section.Heading` remains the plain heading text so existing citations (`[Doc: path#Heading]`), FTS5 queries, and tests stay 100% compatible.
* **No CGO / No Globals:** Pure Go implementation using existing `goldmark` (`extension.Table`), `fsnotify`, and `modernc.org/sqlite`.
* **Clean Architecture:** Each improvement is isolated to its owning package (`internal/ai`, `internal/service`, `internal/repository`, `internal/watcher`, `internal/parser`).
* **Code Standards:** Apache-2.0 SPDX headers and English comments in all touched and newly created files.

## 2. Technical Design

### A. Citation Verification & Multi-Turn Retrieval (`internal/ai`)
* **`conversation.Session.LastUserQuery()`:** Returns the most recent `user` message content (or `""` if none).
* **`Assistant.ask()`:**
  - Builds `retrievalQuery := question`. If `session != nil`, prepends `session.LastUserQuery()` when non-empty so `retriever.Retrieve(ctx, retrievalQuery, intent)` resolves pronouns/follow-ups against prior context.
  - Passes the original `question` to `prompt.BuildPrompt` and `Answer.Question`.
* **`collectSources()`:**
  - Builds an allow-set of valid document paths from `blocks` and `snippets`.
  - Filters `citations.ExtractCitations(response)` so any citation whose `Path` is not in the allow-set is dropped before deterministic block sources are appended.

### B. Two-Stage Change Detection & Scoped Embedding Trigger (`internal/service`, `internal/repository`)
* **`SQLiteRepository.GetDocumentByPath()`:** Also scans `modified_at` into `doc.ModifiedAt`.
* **`Parser.ReadAndHash(path)` / `Parser.ParseContent(path, id, content, modTime)`:**
  - Splits file reading + SHA-256 hashing from AST parsing.
* **`IndexerService.indexFile(ctx, path) (bool, error)`:**
  - **Stage 1 (Stat Prefilter):** Calls `os.Stat(path)`. If `!s.force && existingDoc != nil && existingDoc.ID == id && existingDoc.HasMarkdown && !existingDoc.ModifiedAt.IsZero() && existingDoc.ModifiedAt.Equal(stat.ModTime())`, returns `(false, nil)` immediately without reading the file or parsing the AST.
  - **Stage 2 (Hash Prefilter):** Reads file bytes and computes SHA-256 hash. If `!s.force && existingDoc != nil && existingDoc.ID == id && existingDoc.Hash == hashStr && existingDoc.HasMarkdown`, returns `(false, nil)` without running `extractAST` or `UpsertDocument`.
  - Otherwise runs `ParseContent` and `UpsertDocument`, returning `(true, nil)`.
* **`IndexerService.IndexFile(ctx, path)`:** Calls `s.embedPending(ctx)` only when `changed == true`.

### C. File Watcher Debouncing & Dynamic Subdirectories (`internal/watcher`)
* **Debounce Loop:**
  - Adds a configurable `debounceDelay` (default `150ms`) to `Watcher`.
  - Collects file events in a pending map (`map[string]struct{}`) and resets a timer on each event.
  - When the timer fires, flushes pending paths: if the file still exists on disk, calls `w.indexer.IndexFile(ctx, path)`; if removed/renamed away, calls `w.indexer.RemoveFile(ctx, path)`.
* **Dynamic Subdirectory Registration:**
  - When an `fsnotify.Create` event targets a directory (and `!service.ShouldSkipPath(path)`), walks the new directory subtree, registers directories with `w.fsWatcher.Add`, and queues any `.md` files already inside it.

### D. GFM Table Extraction, Heading Breadcrumbs & Section Sub-Chunking (`internal/parser`, `internal/service`)
* **GFM Tables:** Enable `extension.Table` in `goldmark.New(goldmark.WithExtensions(meta.Meta, extension.Table))`. Handle `*east.TableRow` / `*east.TableCell` in `extractAST` to render Markdown table rows (`| cell1 | cell2 |`) and extract wikilinks/tags from cells.
* **Heading Breadcrumbs (`Section.HeadingPath`):**
  - Maintain a heading stack by level (`1..6`) during AST traversal.
  - Keep `Section.Heading` as the plain heading title for full backward compatibility.
  - Populate `Section.HeadingPath` (e.g. `"Architecture > Security"`) on `entities.Section` and `repository.EmbeddableSection` (or derive in `EmbeddableSections` / `sections` table). To avoid any schema migration risk while keeping old DBs compatible, store `heading_path` or reconstruct hierarchical heading paths during `EmbeddableSections` by scanning document sections in order by `level`!
  - Reconstructing the breadcrumb path from `(heading, level)` in `EmbeddableSections` requires **zero schema changes** and works automatically on existing databases as well.
* **Sub-Chunking Long Sections with Overlap:**
  - After collecting section content in `extractAST`, any section whose rune length exceeds `maxSectionRunes = 1800` is split into overlapping chunks (`target = 1800` runes, `overlap = 200` runes, breaking at paragraph `\n\n`, line `\n`, or sentence `. ` boundaries).
  - Each sub-chunk keeps the exact same `Heading` and `Level` and gets a unique ID via `sectionID(sec.Heading)` (`<docID>-<heading>`, `<docID>-<heading>#2`, ...).

### E. Automated Retrieval Evaluation Suite (`internal/ai/hybrid/eval_test.go`)
* Implement `precisionAtK`, `recallAtK`, `mrrAtK`, and `ndcgAtK`.
* Test a multi-document technical vault across all five query types (`fact`, `entity`, `impact`, `architecture`, `exploration`) and assert `Recall@5 >= 0.85`, `MRR@5 >= 0.80`, and `NDCG@5 >= 0.80`.
