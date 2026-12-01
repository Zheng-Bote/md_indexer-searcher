<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Hardware- and Model-Aware Context Budget

**Issue:** [#84](https://github.com/Zheng-Bote/md_indexer-searcher/issues/84)  
**Status:** Implemented

## 1. Feature Intent

Pick the context budget of local models from host hardware and the selected model instead of the fixed CPU default of 4000 tokens, so that reading the prompt takes about 45 s.

## 2. Requirements (EARS Syntax)

1. **Per-request budget:** **WHERE** `POST /api/ai/ask` or `/api/ai/ask/stream` contains `max_context_tokens`, **THE SYSTEM SHALL** use it (clamped to 1000–262144) as the context budget of a local model.
2. **Explicit config wins:** **IF** `max_context_tokens` is set explicitly (config file, `MD_AI_MAX_CONTEXT_TOKENS`, `-max-context-tokens`), **THEN THE SYSTEM SHALL** ignore the request value and report `active.max_context_tokens_configured`.
3. **Model details:** **THE SYSTEM SHALL** report `context_length`, `expert_count` and `expert_used_count` of local models in `GET /api/ai/models`, from Ollama `/api/show`.
4. **Heuristic (desktop):** **THE SYSTEM SHALL** compute `budget = prefill rate × 45 s` with prefill rate = 2500 (Apple Silicon) or 620 (other, assumed CPU) divided by the effective billions of parameters (MoE: total × used/count × 3), rounded down to 1000, clamped to 2000–16000 (12000 on Apple Silicon below 24 GB), and capped at `context_length − max_tokens − 1000`.
5. **Visibility:** **THE SYSTEM SHALL** show the budget and its origin (automatic, ai.yaml, cloud, default) below the answer model.
6. **Cloud:** **THE SYSTEM SHALL** keep `cloud_max_context_tokens` for cloud models.

## 3. Calibration

| Model (M1 Max, 32 GB) | Measured prefill | Budget |
|---|---|---|
| qwen3:14b | ~170 tok/s | 7000 |
| gemma4:12b | ~220 tok/s | 9000 |
| qwen3:30b-a3b-instruct-2507 (MoE) | ~460 tok/s | 16000 (cap) |
| qwen3:14b on CPU (62 GB) | ~42 tok/s | 2000 |

## 4. Open

- GPU detection on Linux/Windows (NVIDIA): such hosts are treated as CPU for now.
- A manual override in the app (beyond `ai.yaml`).
