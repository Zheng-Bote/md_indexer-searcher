<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Task Breakdown: Test Selected Answer Model Connectivity & Latency

**Issue:** [#48](https://github.com/Zheng-Bote/md_indexer-searcher/issues/48)  
**Spec:** [spec.md](./spec.md) · **Plan:** [plan.md](./plan.md)

## Tasks

### Task 1: Go Model Test Endpoint (`internal/ai`, `internal/api/rest`, `openapi.yaml`)
- [x] Add `ModelTestResult` to `internal/ai/model/types.go`.
- [x] Add `TestModel` to `internal/ai/assistant/assistant.go`.
- [x] Add `POST /api/ai/models/test` to `internal/api/rest/server.go` and document in `openapi.yaml`.
- [x] Add unit tests in `internal/api/rest/server_test.go`.

### Task 2: Angular Answer Model Test Button (`apps/desktop/src/app`)
- [x] Add `ModelTestResult` to `core/api.types.ts` and `testModel` to `core/api-client.service.ts`.
- [x] Add "Modell testen" button, latency display, and error display to `workspace/model-selector.ts`.
- [x] Add unit tests in `core/api-client.service.spec.ts` and `workspace/model-selector.spec.ts`.
