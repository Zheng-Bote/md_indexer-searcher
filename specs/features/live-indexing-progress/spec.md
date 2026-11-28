<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Live Indexing & Embedding Progress Bar (Desktop)

**Issue:** [#54](https://github.com/Zheng-Bote/md_indexer-searcher/issues/54)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

While `md-indexer` is indexing a vault and computing section embeddings, display a real-time progress bar and phase/counter summary (`Notizen: X / Y`, `Embeddings: X / Y`) in the desktop app instead of an indeterminate notice.

## 2. Requirements (EARS Syntax)

1. **Structured Progress Logging:**
   **WHILE** `md-indexer` performs `IndexAll`, **THE SYSTEM SHALL** count all Markdown files to index first, emit structured progress lines for file indexing (`Indexing progress done=X total=Y`) and section embedding (`Embedding progress done=X total=Y`).
2. **Sidecar Progress Parsing & Forwarding:**
   **WHILE** the Tauri sidecar manager is running `md-indexer`, **THE SYSTEM SHALL** parse file and embedding progress updates from the sidecar output and emit `BackendStatus.progress` (`phase`: `"files"` | `"embeddings"`, `done`, `total`) via `backend-status` events.
3. **Desktop Progress Bar:**
   **WHILE** the backend state is `indexing`, **THE SYSTEM SHALL** render an accessible progress bar (`role="progressbar"`) with the current phase, completed/total counts, and percentage in `BackendNotice`.
