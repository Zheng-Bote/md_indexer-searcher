<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Architecture Plan: Test Selected Answer Model Connectivity & Latency

**Issue:** [#48](https://github.com/Zheng-Bote/md_indexer-searcher/issues/48)  
**Spec:** [spec.md](./spec.md)

## 1. Technical Design

### A. Go Backend (`internal/ai/model`, `internal/ai/assistant`, `internal/api/rest`)

1. **`model.ModelTestResult`:**
   ```go
   type ModelTestResult struct {
       Model      string `json:"model"`
       Provider   string `json:"provider"`
       Locality   string `json:"locality"`
       DurationMs int64  `json:"duration_ms"`
   }
   ```
2. **`Assistant.TestModel(ctx, ref)`:**
   - Calls `a.resolve(ref)` to obtain the target `LLMProvider` and `locality`.
   - Measures `start := time.Now()` and calls `tgt.provider.Generate(ctx, &model.GenerateRequest{Model: tgt.model, Prompt: "Respond with OK.", Temperature: 0, MaxTokens: 16})`.
   - Returns `&model.ModelTestResult{Model: resp.Model, Provider: tgt.provider.Name(), Locality: tgt.locality, DurationMs: time.Since(start).Milliseconds()}` or the unwrapped provider error.
3. **`POST /api/ai/models/test` (`internal/api/rest/server.go`):**
   - Returns `501` when `s.assistant == nil`.
   - Parses optional `{"model": {"provider": "...", "name": "..."}}`.
   - Calls `s.assistant.TestModel(r.Context(), req.Model)` and maps errors via `respondAskError(w, err)`.

### B. Angular Frontend (`apps/desktop/src/app`)

1. **`ApiClient.testModel(model?: ModelRef | null): Promise<ModelTestResult>`:**
   - Calls `POST /api/ai/models/test`.
2. **`ModelSelector` (`workspace/model-selector.ts`):**
   - Adds `testing = signal(false)`, `testResult = signal<ModelTestResult | null>(null)`, `testError = signal<string | null>(null)`.
   - Renders a "Modell testen" button below the answer model select (disabled while `disabled()` or `testing()`).
   - Displays `Erreichbar (${res.duration_ms} ms)` on success or the classified provider error on failure, and refreshes the model list on success (so newly loaded local Ollama models get the `geladen` mark).
   - Clears `testResult` and `testError` when the user switches the answer model.
