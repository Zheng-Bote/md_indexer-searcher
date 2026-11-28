<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Vault Statistics & Embedding Coverage Indicator (Desktop)

**Issue:** [#55](https://github.com/Zheng-Bote/md_indexer-searcher/issues/55)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Display a concise summary of the indexed vault (notes, sections, entities, links, and section embeddings for the active embedding model) under the vault picker, and warn when embeddings are missing or incomplete for the selected embedding model.

## 2. Requirements (EARS Syntax)

1. **Vault Stats Endpoint (`GET /api/stats`):**
   **WHEN** `md-api` receives `GET /api/stats`, **THE SYSTEM SHALL** return counts for `documents`, `sections`, `entities`, `links`, `embedded_sections` (for the active embedding model), and `embedding_model` via the search engine and repository layer in the standard `APIResponse` envelope.
2. **Sidebar Stats Display:**
   **WHILE** a vault is indexed (`ready`), **THE SYSTEM SHALL** display the document, entity, and embedding counts in the sidebar under the vault picker.
3. **Missing Embeddings Hint:**
   **IF** an embedding model is selected and `embedded_sections < sections` (with `sections > 0`), **THEN THE SYSTEM SHALL** display a hint that embeddings are incomplete and can be updated via "Neu indexieren".
