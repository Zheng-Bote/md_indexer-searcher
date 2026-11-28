<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Task Breakdown: Hardware-Aware Model Recommendations for Markdown Q&A

**Issue:** [#49](https://github.com/Zheng-Bote/md_indexer-searcher/issues/49)  
**Spec:** [spec.md](./spec.md) · **Plan:** [plan.md](./plan.md)

## Tasks

### Task 1: Tauri Hardware Inspection (`apps/desktop/src-tauri`)
- [x] Create `src/sysinfo.rs` with `SystemInfo`, cross-platform RAM detection, and unit tests.
- [x] Register `system_info` Tauri command in `src/lib.rs`.

### Task 2: Angular Recommendation Heuristics & UI (`apps/desktop/src/app`)
- [x] Expose `systemInfo` in `BackendService` and `WorkspaceService`.
- [x] Implement `recommendModels` in `workspace/model-options.ts` and unit tests in `workspace/model-options.spec.ts`.
- [x] Render clickable recommendation badges under the answer and embedding model selectors in `workspace/model-selector.ts`.
