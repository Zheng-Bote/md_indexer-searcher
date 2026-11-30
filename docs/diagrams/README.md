# Architecture & System Diagrams

This directory contains standalone, editorial diagrams for **md-indexer-searcher**, built with the [`diagram-design`](../../.agents/skills/diagram-design/SKILL.md) skill.

The diagrams follow the editorial design system, conventions, and philosophy created by **Cathryn Lavery** at [diagramdesign.dev](https://diagramdesign.dev/).

Every diagram is a single, dependency-free HTML document rendering accessible inline SVG, styled with the project's cool editorial design system (warm paper, jet-black ink, blue-slate accents, burnt-tangerine focal points, and Geist typography).

---

## Diagram Catalog

| File                                             | Visual Type               | Scope & Description                                                                                                                                                                                                 |
| ------------------------------------------------ | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [architecture.md](architecture.md)               | **Architecture**          | High-level system architecture showing client applications (Tauri GUI & CLI), ingestion pipeline, SQLite persistence (FTS5 & Vector), and the hybrid AI retrieval engine.                                           |
| [indexing-pipeline.html](indexing-pipeline.md)   | **Data Flow / Flowchart** | Two-stage change detection and ingestion logic: fsnotify debouncing (500ms), Stage 1 `os.Stat` mod-time check, Stage 2 SHA-256 hash comparison, AST chunking (>1800 runes), and scoped embedding indexing.          |
| [search-rag-sequence.md](search-rag-sequence.md) | **Sequence**              | Time-ordered multi-actor sequence: multi-turn query enrichment, parallel FTS5 and vector query, Reciprocal Rank Fusion (RRF), LLM streaming, and citation hallucination verification.                               |
| [db-schema.md](db-schema.md)                     | **Database Schema**       | Physical SQLite schema with column-level foreign keys, SQL types, constraint chips (`PK`, `FK`, `UQ`, `NN`), and `ON DELETE CASCADE` relationships across vault documents, sections, embeddings, and chat sessions. |
| [index.html](index.html)                         | **Overview Hub**          | Browser navigation portal linking all 4 diagrams.                                                                                                                                                                   |

---

## Viewing Diagrams

Open any diagram or the overview directly in any browser:

```bash
# Open overview catalog
open docs/diagrams/index.html

# Or open individual diagrams
open docs/diagrams/architecture.md
open docs/diagrams/indexing-pipeline.md
open docs/diagrams/search-rag-sequence.md
open docs/diagrams/db-schema.md
```

## Quality Assurance & Verification

All diagrams conform to the skill quality specifications:

- **Accessible SVG Contract:** role `img`, `aria-labelledby`, prefixed `<title>` and `<desc>`.
- **Taste Gate & Complexity Budget:** ≤ 9 nodes, ≤ 12 edges, ≤ 2 focal elements per diagram.
- **Connector Geometry:** Orthogonal routing only, label masking plates with clean gaps, fan attach points separated by ≥ 12px, zero overlap or transit behind boxes.
- **Automated Validation:** Verified with `python3 .agents/skills/diagram-design/scripts/self_check.py` and `verify_geometry.py`.

---

## Attribution & Credits

- **Design System & Methodology:** [diagramdesign.dev](https://diagramdesign.dev/)
- **Author:** Cathryn Lavery
