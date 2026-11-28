<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Hardware-Aware Model Recommendations for Markdown Q&A (Desktop)

**Issue:** [#49](https://github.com/Zheng-Bote/md_indexer-searcher/issues/49)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Help users choose the best-fitting available local or configured cloud answer model and embedding model for Markdown/text Q&A based on their host system configuration (total RAM in GB, CPU cores, architecture) and the models reported by `md-api`. Display the recommendation as an inline hint/badge directly beneath the model selectors with a click action to apply the recommendation.

## 2. Requirements (EARS Syntax)

1. **System Hardware Inspection:**
   **WHEN** the desktop app starts, **THE SYSTEM SHALL** detect the host's total system memory (in GB), CPU core count, and architecture via a Tauri command (`system_info`).
2. **Local & Cloud Answer Model Recommendation:**
   **WHEN** the model list and system hardware info are loaded, **THE SYSTEM SHALL** recommend the best-fitting available local answer model whose parameter size fits the system RAM (`< 16 GB`: up to `9B`, `16–31 GB`: up to `16B`, `>= 32 GB`: up to `35B`; preferring Markdown/text reasoning families such as `qwen3`, `qwen2.5`, `gemma3`, `llama3`), and **SHALL** also recommend the top configured cloud model when cloud models are available.
3. **Embedding Model Recommendation:**
   **WHEN** local embedding models are available, **THE SYSTEM SHALL** recommend the best available embedding model for multilingual Markdown knowledge graphs (preferring `bge-m3` on systems with `>= 8 GB` RAM, or `nomic-embed-text` / `mxbai-embed-large` / the first available embedding model).
4. **Inline Recommendation Hint & Quick Apply:**
   **WHERE** a recommended model is available, **THE SYSTEM SHALL** display a concise recommendation hint/badge beneath the respective model selector (including detected system RAM) with a click action to apply the recommended model when it is not already selected.

## 3. Scope & Affected Components

- `apps/desktop/src-tauri/src/sysinfo.rs`: Cross-platform total RAM (GB), CPU cores, and architecture detection without external dependencies.
- `apps/desktop/src-tauri/src/lib.rs`: Register `system_info` Tauri command.
- `apps/desktop/src/app/core/backend.service.ts`: Fetch and expose `systemInfo` signal on startup.
- `apps/desktop/src/app/workspace/model-options.ts`: Pure recommendation function `recommendModels(models, systemInfo)` returning recommended local answer model, cloud answer model, and embedding model.
- `apps/desktop/src/app/workspace/model-selector.ts`: Render recommendation badges/buttons beneath the answer model and embedding model selectors.

## 4. SpecDD Architecture Alignment (Drift Control)

- [x] **Architecture:** Pure client-side hardware inspection and model list filtering in `apps/desktop`; no direct database or vault access.
- [x] **Standards:** SPDX headers (`Apache-2.0`) and English source comments/documentation.
