<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Fast Vector Retrieval for Large Vaults

**Issue:** [#97](https://github.com/Zheng-Bote/md_indexer-searcher/issues/97)  
**Status:** Implemented (requirements 1–3, 5); requirement 4 (persistent vector file for one-shot `md-ai`) deferred

## 1. Feature Intent

Keep vector retrieval fast on vaults with 100,000+ section embeddings, including while md-indexer is still embedding.

## 2. Requirements (EARS Syntax)

1. **Timings:** **THE SYSTEM SHALL** report `vector_timings` (`embed_ms`, `load_ms`, `score_ms`, `vectors`, `cache`) in the retrieval plan.
2. **Incremental cache:** **WHEN** embeddings were added or re-embedded since the cache was built, **THE SYSTEM SHALL** load only rows with `created_at` at or after the previous newest one, replacing re-embedded sections, within one read transaction; **IF** fewer embeddings are stored than cached, **THEN THE SYSTEM SHALL** rebuild the cache.
3. **Scoring:** **THE SYSTEM SHALL** normalize vectors once at load and score with float32 dot products in parallel, keeping a bounded top-k per worker.
4. **Removed sections:** **THE SYSTEM SHALL** drop embeddings of removed sections when loading candidates and widen the search until the limit is reached or no candidates are left.
5. **Target:** Warm-cache vector retrieval stays well below 1 s for ~100k embeddings on an Apple M1 Max.

## 3. Measurements (eBooks vault, M1 Max, md-indexer embedding in parallel)

| | Before | After |
|---|---|---|
| Scoring 112–116k vectors | ~155 ms | ~13 ms |
| Load, follow-up question during indexing | 1.0–1.4 s (full reload) | ~360 ms (incremental) |
| Load, unchanged index | 0 ms | 0 ms |
| Load, first question of a process | ~1.4 s | ~1.2 s |

## 4. Open

- An index on `section_embeddings(model, created_at)` would speed up incremental loads further; it has to be created by md-indexer (schema change).
- One-shot `md-ai` runs still load all vectors once (~1.2 s per 100k); md-api (used by the desktop app) keeps the cache.
