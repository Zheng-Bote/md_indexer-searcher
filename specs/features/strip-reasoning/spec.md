<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Strip Model Reasoning from Answers

**Issue:** [#87](https://github.com/Zheng-Bote/md_indexer-searcher/issues/87)  
**Status:** Implemented

## 1. Feature Intent

Some models ignore `think: false` and emit their reasoning as answer text, ending it with `</think>`; the opening `<think>` is often part of the prompt template and missing from the output (observed with `qwen3:30b-a3b`). Answers shall contain only the answer, also while streaming.

## 2. Requirements (EARS Syntax)

1. **Final answer (`internal/ai/reasoning.Strip`):** **WHEN** a generated answer contains `</think>`, **THE SYSTEM SHALL** return only the text after the last `</think>`; an unterminated leading `<think>` block counts as reasoning only.
2. **Post-processing:** **THE SYSTEM SHALL** extract citations and knowledge gaps from, and store in the session, the answer without reasoning; `usage.output_tokens` keeps counting the reasoning.
3. **Reasoning only:** **IF** nothing remains after removing the reasoning, or a model known to emit reasoning returns no `</think>` and reached `max_tokens` (reasoning cut off), **THEN THE SYSTEM SHALL** fail with provider error kind `truncated`.
4. **Streaming (`reasoning.StreamFilter`):** **WHILE** streaming, **THE SYSTEM SHALL** withhold a leading `<think>` block until `</think>`; **IF** `</think>` appears after tokens were already streamed, **THEN THE SYSTEM SHALL** signal a reset (`/api/ai/ask/stream` event `{"type":"reset"}`) and stream only the text after the tag.
5. **Learning:** **WHEN** a model has emitted reasoning once, **THE SYSTEM SHALL** withhold its streamed tokens from the start until `</think>` for the lifetime of the assistant (md-api process), and forward the final answer if no reasoning follows.
6. **Clients:** **WHEN** the desktop app receives `reset`, **THE SYSTEM SHALL** clear the streamed preview; `md-ai --stream` prints a notice that the text above was reasoning.

## 3. Decisions

- Applied to all providers, since OpenAI-compatible providers can return the same tags.
- No per-model configuration; models are detected from their output.

## 4. Known Limitation

- Reasoning without any tag cannot be recognized the first time a model is used in a process: if a reasoning model hits `max_tokens` before `</think>` on its first question, the cut-off reasoning is returned as the answer. `md-api` remembers the model for later questions; each `md-ai` run starts unaware. Using a non-thinking variant of the model avoids the issue.
