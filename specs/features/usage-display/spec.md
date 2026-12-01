<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Token Usage, Context Budget and Cost per AI Answer

**Issue:** [#75](https://github.com/Zheng-Bote/md_indexer-searcher/issues/75)  
**Status:** Implemented

## 1. Feature Intent

Show per answer how many tokens were used, how full the context budget was (and whether retrieved matches were left out), and – for priced cloud models only – the estimated cost.

## 2. Requirements (EARS Syntax)

1. **Usage:** **WHEN** an answer is generated, **THE SYSTEM SHALL** include `usage` with `prompt_tokens`, `output_tokens`, `context_tokens`, `context_budget` (`max_context_tokens` for local, `cloud_max_context_tokens` for cloud models), `context_truncated` and `dropped_blocks` in `POST /api/ai/ask` and the `done` event of `/api/ai/ask/stream`; retrieve-only results have no usage.
2. **Estimation:** **IF** the provider reports no token counts, **THEN THE SYSTEM SHALL** estimate them (~3 bytes per token) and set `estimated: true`.
3. **Cost:** **WHERE** the answering model is a cloud model listed in `pricing` (price per 1M input/output tokens, ISO 4217 currency, default USD), **THE SYSTEM SHALL** report `estimated_cost`; local models and unpriced cloud models report no cost.
4. **Desktop:** **WHEN** an answer is shown, **THE SYSTEM SHALL** show one line below it, e.g. `3,1k → 420 Tokens · Kontext 78 %`, with `(gekürzt, N Treffer weggelassen)` for a truncated context and `~0,0042 $` for priced cloud models.
5. **CLI:** **WHERE** `md-ai` prints an answer, **THE SYSTEM SHALL** print a `Usage:` line with the same information.

## 3. Decisions

- Token counts and context budget use are shown for local and cloud models; cost only for cloud models.
- No default prices are shipped; prices are configured by the user.
