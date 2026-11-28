<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Test Selected Answer Model Connectivity & Latency (Desktop)

**Issue:** [#48](https://github.com/Zheng-Bote/md_indexer-searcher/issues/48)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Allow users in the desktop app to test the currently selected answer model via a "Modell testen" button directly beneath the answer model selector. The test sends a minimal ping prompt (`Antworte nur mit OK.`) without any vault context to the provider and reports reachability, API key validity, and response latency in milliseconds.

## 2. Requirements (EARS Syntax)

1. **Model Test Endpoint (`POST /api/ai/models/test`):**
   **WHEN** `md-api` runs with `-ai` and receives `POST /api/ai/models/test` with `model: {provider, name}`, **THE SYSTEM SHALL** send a minimal prompt without vault context to the resolved provider and return `model`, `provider`, `locality`, and `duration_ms` in the standard `APIResponse` envelope.
2. **Classified Provider Errors:**
   **IF** the provider test fails (e.g., invalid API key, rate limit, unreachable Ollama daemon, unknown model), **THEN THE SYSTEM SHALL** respond with the classified `error_kind` (`400` / `502`) and never fall back to another model or provider.
3. **Desktop Test Action:**
   **WHEN** the user clicks "Modell testen" under the answer model selector, **THE SYSTEM SHALL** show a busy indicator, call `POST /api/ai/models/test` for the selected answer model, and display either the success status with response time in `ms` or a specific error message.
4. **Reset on Model Switch:**
   **WHEN** the user selects a different answer model, **THE SYSTEM SHALL** clear the previous test result.

## 3. Scope & Affected Components

- `internal/ai/model/types.go`: Add `ModelTestResult` struct (`Model`, `Provider`, `Locality`, `DurationMs`).
- `internal/ai/assistant/assistant.go`: Add `TestModel(ctx, ref)` method that resolves `ref`, sends a minimal `GenerateRequest` (`Prompt: "Respond with OK."`, `MaxTokens: 16`) without touching the retriever or database, and measures elapsed duration in milliseconds.
- `internal/api/rest/server.go`, `openapi.yaml`: Add `POST /api/ai/models/test`.
- `apps/desktop/src/app/core/api.types.ts`, `api-client.service.ts`: Add `ModelTestResult` and `testModel(model)`.
- `apps/desktop/src/app/workspace/model-selector.ts`: Add "Modell testen" button and inline result/error feedback under the answer model selector; reset on model change.

## 4. SpecDD Architecture Alignment (Drift Control)

- [x] **Architecture:** LLM backends are accessed only through `provider.LLMProvider` inside `internal/ai/assistant`.
- [x] **Security:** No vault content is accessed or transmitted during a model test; API keys remain inside `md-api`; no provider fallback.
- [x] **Standards:** SPDX headers (`Apache-2.0`) and English comments/documentation.
