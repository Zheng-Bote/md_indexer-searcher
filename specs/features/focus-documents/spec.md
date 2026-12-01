<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Focus Documents for Complete Retrieval

**Issue:** [#88](https://github.com/Zheng-Bote/md_indexer-searcher/issues/88)  
**Status:** Implemented

## 1. Feature Intent

Questions about a specific document (a list, an architecture) received only fragments: section-level ranking missed the obvious document (`GeoGallery ADR`), delivered 3 of 10 list items, used ~1/6 of the budget, and padded it with unrelated sections.

## 2. Requirements (EARS Syntax)

1. **Selection:** **WHEN** document titles share query terms, **THE SYSTEM SHALL** select up to two focus documents with the most shared terms (prefix and stem forms count; ADR titles first for architecture/ADR questions). A single shared word counts only for the best fused document, or if it matches exactly and a fused document has that title word. Without title matches there is no focus.
2. **Outline:** **THE SYSTEM SHALL** add an outline of the deduplicated headings of each focus document with high context priority (2), capped at ~120 lines / 3 KB (top heading levels first), and without listing it as a source of its own.
3. **Further sections:** **THE SYSTEM SHALL** add the remaining non-empty sections of focus documents in document order with priority 5, after the top hits; documents with more than 40 sections contribute only the sections around their fused hits (±2, at most 40). The first focus document's sections precede the second's.
7. **Budget:** **WHEN** a context block does not fit into the remaining budget, **THE SYSTEM SHALL** skip it and continue with smaller blocks (#95).
4. **Filter:** **THE SYSTEM SHALL** drop fused sections of non-focus documents below 30% of the best fused score and, when focus documents exist and vector search ran, sections found by only one of full-text and vector search; graph and entity hits are kept.
5. **Graph depth:** **THE SYSTEM SHALL** walk the graph to depth 2 for architecture questions.
6. **Transparency:** **THE SYSTEM SHALL** report `plan.focus_documents` and `plan.filtered`.

## 3. Decisions

- Outline plus further sections (not only one of them).
- The relative 30% threshold alone is ineffective on RRF scores (rank 1 and rank 25 differ by ~30%); source agreement was added beside focus documents.
- No focus without a title match (the earlier "two of the top five sections" fallback pulled unrelated documents into unanswerable questions).

## 4. Verification

Real vault (85 notes), `qwen3:30b-a3b-instruct-2507`, budget 8000: the 10-item scanner list and the GeoGallery architecture are now answered completely; the unanswerable Kubernetes question gets no focus document.
