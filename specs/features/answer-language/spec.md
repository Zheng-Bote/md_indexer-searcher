<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Explicit Answer Language

**Issue:** [#98](https://github.com/Zheng-Bote/md_indexer-searcher/issues/98)  
**Status:** Implemented

## 1. Feature Intent

Models weigh the dominant language of a long context more than the indirect rule "answer in the language of the question"; a German question over English books was answered in English.

## 2. Requirements (EARS Syntax)

1. **Detection (`prompt.DetectLanguage`):** **WHEN** a question clearly is German or English (German/English function words; umlauts and ß count for German), **THE SYSTEM SHALL** name that language explicitly in the system prompt, after the base rules and the intent note and before mode instructions.
2. **Fallback:** **IF** the language cannot be told (too short or mixed), **THEN THE SYSTEM SHALL** keep only the existing general rule.
3. **Unchanged content:** **THE SYSTEM SHALL** ask to keep quotes, code and technical terms unchanged.
4. **Scope of detection:** **THE SYSTEM SHALL** detect the language on the current question only, not on the session history.

## 3. Open

- An explicit setting (`answer_language`) that overrides detection; not needed so far.
