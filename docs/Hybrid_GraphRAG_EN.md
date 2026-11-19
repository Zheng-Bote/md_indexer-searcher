---
# SPDX-FileCopyrightText: 2026 Zheng-Bote
# SPDX-License-Identifier: Apache-2.0

type: architecture-spec
name: Hybrid_GraphRAG_EN
title: "Advanced Hybrid GraphRAG Retriever (md-ai)"
description: "Architecture design, pipeline stages, configuration, and concrete walkthroughs for each query class of the local Hybrid GraphRAG retriever."
status: active
references:
  - Hybrid_GraphRAG_DE
  - architektur_erweiterung_en
tags:
  - hybrid-graphrag
  - architecture
  - retriever
  - ollama
  - vector-search
---

# Advanced Hybrid GraphRAG Retriever (`md-ai`)

This document describes the architectural design, pipeline stages, configuration, and concrete walkthroughs for each query class of the local Hybrid GraphRAG retriever (`internal/ai/hybrid` and `internal/embedding`). The German original of this document is located at `docs/Hybrid_GraphRAG_DE.md`.

---

## 1. Architectural Overview

The hybrid retriever operates completely locally on the SQLite database (`knowledge.db` or `<vault>/.md_indexer/md_indexer.db`, in strictly read-only mode) and combines four retrieval sources using weighted Reciprocal Rank Fusion (RRF):

```mermaid
flowchart TD
    Q["User Query"] --> CLF["Rule Classifier\n(Intent)"]
    CLF --> PLN["Retrieval Planner\n(QueryType & RetrievalPlan)"]
    PLN --> FTS["Section FTS5\n(bm25: Title 1.0, Heading 0.8,\nTags 0.7, Content 0.5, Metadata 0.4)"]
    PLN --> VEC["Vector Retrieval\n(Ollama Embeddings: bge-m3,\nCosine Similarity >= 0.55)"]
    PLN --> ENT["Entity & Gap Retriever\n(entities, entity_properties,\nentity_relations, KnowledgeGaps)"]
    FTS --> SEEDS["Top Seed Documents"]
    ENT --> SEEDS
    VEC --> SEEDS
    SEEDS --> GRP["Weighted BFS Graph Expansion\n(USES 1.0, DEPENDS_ON 0.9, ADR 0.8,\nCONTAINS 0.5, LINKS_TO 0.4, SHARES_TAG 0.3)"]
    FTS --> FUS["Plan-Aware RRF Fusion\n(Max 3 Sections/Doc)"]
    VEC --> FUS
    ENT --> FUS
    GRP --> FUS
    GRP --> CHN["Multi-Hop Reasoning Chains"]
    FUS --> ARC["Architecture Context Synthesis\n(Services, Components, Pipelines, ADRs)"]
    FUS --> CB["Context Builder & Compression\n(Near-Duplicate Filter, Score Sort,\nSecret Redaction, Token Budget)"]
    CHN --> CB
    ARC --> CB
    ENT --> CB
    CB --> LLM["Local Ollama LLM\n(qwen3:14b / gemma3:12b)"]
    LLM --> ANS["Grounded Answer\n(Deterministic Sources, KnowledgeGaps, Plan)"]
```

---

## 2. Walkthroughs per Query Class (Deliverable 14)

### 2.1 Fact Query (`QueryFact`)

- **Example Query:** `What is ADR-003?`
- **Classifier Intent:** `adr`
- **Retrieval Plan:**
  ```json
  {
    "query_type": "fact",
    "use_fts": true,
    "use_entities": false,
    "use_graph": false,
    "use_vectors": true,
    "graph_depth": 0,
    "max_results": 8
  }
  ```
- **Execution Flow:**
  1. `Terms("What is ADR-003?")` filters stop words and extracts the search terms `["adr", "003"]`.
  2. `SQLiteFTS` queries `fts_sections` using BM25 weights (Title `1.0`, Heading `0.8`, Tags `0.7`, Content `0.5`, Metadata `0.4`).
  3. `SQLiteVectors` computes the query embedding locally via Ollama (`bge-m3`) and returns semantically relevant sections with Cosine Similarity $\ge 0.55$.
  4. `Fuse` merges FTS and vector candidates; matches containing `ADR` as a distinct word in path or title receive the `adr` strategy (Priority 3 in Context Builder).
  5. No graph traversal required — yielding minimal latency and highly focused context.

---

### 2.2 Entity Query (`QueryEntity`)

- **Example Query:** `What is the Encryption Service?`
- **Classifier Intent:** `entity`
- **Retrieval Plan:**
  ```json
  {
    "query_type": "entity",
    "use_fts": true,
    "use_entities": true,
    "use_graph": false,
    "use_vectors": true,
    "graph_depth": 0,
    "max_results": 10
  }
  ```
- **Execution Flow:**
  1. `SQLiteEntities.Find` detects the named entity `Encryption Service` in `entities`, loads `type_id`, `description`, and `api` from `entity_properties`, direct relations from `entity_relations`, and sections of the defining document.
  2. **Retrieval-Time Knowledge Gap Detection:** Automatically checks whether `Encryption Service` (type `Component`/`Service`) has a description, a linked/referenced ADR, and an API specification section. If an ADR is missing, for instance, a `KnowledgeGap{Entity: "Encryption Service", Reason: "no ADR linked or documented"}` entry is generated.
  3. `Fuse` merges entity sections, FTS5 matches, and vector hits.
  4. The Context Builder assigns the entity definition and its sections to `Priority: 1`.

---

### 2.3 Impact Query (`QueryImpact`)

- **Example Query:** `Which components use Encryption Service?`
- **Classifier Intent:** `impact`
- **Retrieval Plan:**
  ```json
  {
    "query_type": "impact",
    "use_fts": true,
    "use_entities": true,
    "use_graph": true,
    "use_vectors": false,
    "graph_depth": 3,
    "max_results": 15
  }
  ```
- **Execution Flow:**
  1. `SQLiteEntities` and `SQLiteFTS` identify seed documents (e.g., `Encryption Service`).
  2. `SQLiteGraph.Expand` traverses up to `GraphDepth = 3` hops across `entity_relations` (bidirectionally), `links` (wikilinks), and shared specific tags (`SHARES_TAG`, 2–10 documents).
  3. Every edge is weighted (`USES = 1.0`, `DEPENDS_ON = 0.9`, `ADR = 0.8`, `CONTAINS = 0.5`, `LINKS_TO = 0.4`, `SHARES_TAG = 0.3`, `REFERENCES = 0.2`).
  4. Via `Weights.ForPlan`, the graph weight in RRF fusion is boosted to `0.40`, preventing dependent neighbor documents from being displaced by purely lexical hits.
  5. `selectChains` extracts the highest-ranked multi-hop paths as structured `ReasoningChain` records, e.g.:
     ```text
     Reasoning chain:
     - [Transformation Engine] --(USES)--> [Package]
     - [Package] --(USES)--> [Encryption Service]
     - [REST Delivery] --(DEPENDS_ON)--> [Encryption Service]
     ```

---

### 2.4 Architecture Query (`QueryArchitecture`)

- **Example Query:** `How does the Ingestion Pipeline work?`
- **Classifier Intent:** `search` → classified by `Planner` via architectural patterns as `QueryArchitecture`.
- **Retrieval Plan:**
  ```json
  {
    "query_type": "architecture",
    "use_fts": true,
    "use_entities": true,
    "use_graph": true,
    "use_vectors": true,
    "graph_depth": 4,
    "max_results": 15
  }
  ```
- **Execution Flow:**
  1. All four retrieval sources (FTS, vectors, entities, weighted graph up to depth 4) execute in a cascaded pipeline.
  2. `buildArchitectureContext` aggregates all retrieved documents, entities, relations, and reasoning chains into a structured `ArchitectureContext`:
     ```text
     Architecture Context:
     Services: Encryption Service
     Components: REST Delivery, Transformation Engine
     Pipelines: Ingestion Pipeline
     ADRs: ADR-003 Envelope Encryption
     Dependencies:
     - [Ingestion Pipeline] --(LINKS_TO)--> [REST Delivery]
     - [REST Delivery] --(LINKS_TO)--> [Encryption Service]
     - [Encryption Service] --(USES)--> [KMS]
     ```
  3. This block is injected with `Priority: 2` (`Source: architecture-model`) directly after the primary entity definitions, followed by the reasoning chains and deduplicated text sections.

---

### 2.5 Exploratory Search (`QueryExploration`)

- **Example Query:** `Humidity sensor Raspberry Pi`
- **Classifier Intent:** `search`
- **Retrieval Plan:**
  ```json
  {
    "query_type": "exploration",
    "use_fts": true,
    "use_entities": true,
    "use_graph": true,
    "use_vectors": true,
    "graph_depth": 1,
    "max_results": 12
  }
  ```
- **Execution Flow:**
  1. FTS5 finds exact keywords (`Raspberry`, `Sensor`), while semantic vector retrieval (`bge-m3`) identifies compound terms and synonyms like `humidity-logger` or `moisture detector` with high Cosine Similarity.
  2. Graph expansion (`GraphDepth = 1`) pulls in immediately linked notes.
  3. The Context Builder filters near-duplicates (Jaccard $\ge 0.80$), redacts secrets (`[REDACTED]`), conservatively sizes the token budget (`~3 bytes/token`), and deterministically registers all utilized context documents in `Answer.Sources`.
