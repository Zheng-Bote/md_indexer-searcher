<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Fast FTS Document Search & Backlinks Browser (Desktop)

**Issue:** [#57](https://github.com/Zheng-Bote/md_indexer-searcher/issues/57)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Allow users in the desktop app to search notes directly via FTS5 (`GET /api/search?q=`), open matching documents in the `DocumentViewer`, and inspect/follow incoming backlinks (`GET /api/backlinks/{name}`) inside `DocumentViewer` without waiting for an LLM generation call.

## 2. Requirements (EARS Syntax)

1. **Direct Note Search in Desktop UI:**
   **WHEN** the user enters a search query in the note search panel and submits, **THE SYSTEM SHALL** query `GET /api/search?q=` and list matching documents with their title, path, and snippet.
2. **Open in DocumentViewer:**
   **WHEN** the user clicks a search result, **THE SYSTEM SHALL** open the document in `DocumentViewer`.
3. **Backlinks in DocumentViewer:**
   **WHEN** `DocumentViewer` loads a document, **THE SYSTEM SHALL** load incoming backlinks via `GET /api/backlinks/{title}` and render clickable backlink buttons that navigate to the linking document via `GET /api/document?title=<backlink>&from=<currentPath>` while pushing the current document onto the viewer's back history.
