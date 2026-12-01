<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Verify Citations against the Retrieval Context

**Issue:** [#74](https://github.com/Zheng-Bote/md_indexer-searcher/issues/74)  
**Status:** Implemented

## 1. Feature Intent

Report how the model's `[Doc: path#section]` citations match the documents and sections actually delivered in the context. Invented citations stay out of the sources (behaviour since v0.7.0) but are now reported instead of being dropped silently; every source carries a grounding status.

## 2. Requirements (EARS Syntax)

1. **Matching (`internal/ai/citations.Context`):** **WHEN** an answer is generated, **THE SYSTEM SHALL** match each citation against the delivered snippets and context blocks, tolerating case, leading `./`, trailing slashes, relative paths that match exactly one delivered path suffix, and heading slugs (`## Setup & Run` = `setup-run`), and report the delivered path/section.
2. **Status:** **THE SYSTEM SHALL** set `status` on every source: `verified` (cited; path and, if given, section delivered), `path_only` (cited; document delivered, section not), `context` (delivered but not cited).
3. **Unverified:** **IF** a cited document was not delivered, **THEN THE SYSTEM SHALL** leave it out of `sources` and list it (deduplicated) in `citation_check.unverified`.
4. **Summary:** **THE SYSTEM SHALL** include `citation_check: {verified, path_only, context, unverified}` in `POST /api/ai/ask` and in the `done` event of `/api/ai/ask/stream`; retrieve-only results have no check.
5. **Desktop:** **WHERE** sources are listed, **THE SYSTEM SHALL** mark `path_only` ("Abschnitt nicht im Kontext") and `context` ("nicht zitiert") sources and show a warning listing unverified citations.
6. **CLI:** **WHERE** `md-ai` prints sources, **THE SYSTEM SHALL** mark `path_only`/`context` sources and print a warning for unverified citations; `-json` includes `citation_check`.

## 3. Decisions

- Unverified citations are removed from `sources` (no dead links) and reported, not listed with a status.
- Uncited context documents get the extra status `context`.
