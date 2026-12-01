<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Evaluation Harness (`md-ai eval`)

**Issue:** [#72](https://github.com/Zheng-Bote/md_indexer-searcher/issues/72)  
**Status:** Implemented

## 1. Feature Intent

Make model, prompt and retrieval comparisons reproducible: reference questions with expected sources and facts, run for several models and modes, with measurable metrics and regression checks.

## 2. Requirements (EARS Syntax)

1. **Cases:** **THE SYSTEM SHALL** read cases with `id`, `question`, `expect_sources` (file name or path suffix), `expect_facts` (case-insensitive regular expressions), `expect_gap` and `mode_id`, and reject invalid files (no cases, missing id/question, duplicate ids, invalid patterns).
2. **Metrics:** **WHEN** a case is answered, **THE SYSTEM SHALL** compute retrieval recall (expected documents among the sources), citation recall and precision (among cited sources), fact coverage with missing facts, gap correctness (the answer says the vault has no information), unverified citations, duration and tokens; metrics that do not apply are reported as not applicable.
3. **Matrix:** **WHERE** `--models` and/or `--modes` are given, **THE SYSTEM SHALL** run every combination (`provider/name` for known provider IDs, otherwise a local Ollama model; `none` = no mode).
4. **Output:** **THE SYSTEM SHALL** print a summary table and missing facts/errors per case; `--out` writes the JSON report, `--json` prints it.
5. **Retrieval only:** **WHERE** `--retrieval-only` is given, **THE SYSTEM SHALL** measure retrieval recall without calling an LLM.
6. **Baseline:** **WHEN** `--baseline` is given, **THE SYSTEM SHALL** compare runs with the same label and exit non-zero if a metric dropped by more than `--max-drop`.
7. **Robustness:** **IF** a provider call fails, **THEN THE SYSTEM SHALL** record the error for that case and continue.
8. **Read-only:** **THE SYSTEM SHALL** never write into the vault.

## 3. Notes

- Answers vary between runs; on small case sets, single-run comparisons can drop by 20+ points (observed for citation precision with 4 cases). Use a larger `--max-drop` or average several runs.
