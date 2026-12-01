<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Prompt Collection (Modes and Question Templates)

**Issue:** [#67](https://github.com/Zheng-Bote/md_indexer-searcher/issues/67) (desktop: [#68](https://github.com/Zheng-Bote/md_indexer-searcher/issues/68))  
**Status:** Implemented (backend, API, CLI)

## 1. Feature Intent

A user-maintained collection of prompts: **modes** change how an answer is written, **question templates** provide recurring questions with placeholders.

## 2. Requirements (EARS Syntax)

1. **Loading:** **THE SYSTEM SHALL** read the collection from `prompts_file` (default `~/.config/md-indexer/prompts.yaml`) on every `GET /api/ai/prompts` and every question with a mode; a missing file is an empty collection.
2. **Validation:** **IF** an entry is invalid (id format, missing label, unknown kind, mode without `system_append`, template without text, placeholder not in `vars`, unused var, duplicate id), **THEN THE SYSTEM SHALL** skip it and report it in `errors`; invalid YAML is an error.
3. **Listing:** **THE SYSTEM SHALL** return `id`, `label`, `description`, `kind`, `template`, `vars` and `source` (`global`) of valid presets; `system_append` is not exposed.
4. **Modes:** **WHEN** a question has `mode_id`, **THE SYSTEM SHALL** append the mode's `system_append` after the base rules and the intent note; the automatic intent detection keeps running; unknown or non-mode ids return 400 (also before a stream starts).
5. **CLI:** `md-ai --mode <id>` answers in a mode (validated at start); `md-ai prompts` lists the collection (`--json` supported).
6. **Templates** are filled in by clients and sent as normal questions.

## 3. Decisions

- Only a global file in the first version; per-vault prompts are deferred (the format allows them later).
- Re-read on every request instead of only at startup.
- The example collection lives in `docs/prompts.example.yaml` and contains the three former built-in intent notes as modes.
