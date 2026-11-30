# Markdown Indexer - Search Engine Architecture

## Architectural Principles

The system is based on the principles of **Clean Architecture**:

- **Source of Truth**: Markdown files in the filesystem are the only truth. The SQLite database is a pure materialized index and can be deleted and rebuilt at any time.
- **Separation of Concerns**: Strict separation between file parsing (`md-indexer`) and query operations (`md-search` & `md-api`). The search layer has no filesystem access and reads exclusively from the database.
- **Clients via API only**: Client apps under `apps/` talk to the system exclusively through `md-api`; they never open the database or the vault files directly.
- **Concurrent Access**: File databases run in SQLite WAL mode with a busy timeout, so `md-indexer` (writer) and `md-api` / `md-search` (readers) can share one database.
- **Graph Engine via Recursive CTEs**: Graph traversals (dependency trees, impact analysis, shortest paths) are executed in SQLite using recursive Common Table Expressions (`WITH RECURSIVE`), avoiding N+1 query loops while remaining CGO-free.

_System Architecture · Diagram Design_

![Architecture](architecture.svg)

## Component Diagram

```mermaid
graph TD
    FS[File System\nMarkdown Files] --> Watcher
    Watcher --> IndexerService[Indexer Service]
    IndexerService --> Parser[Markdown Parser & Extractor]
    IndexerService --> Embedder[Incremental Embedder\ninternal/embedding]
    IndexerService --> Repo[SQLite Repository]
    Embedder <--> OllamaEmbed[Local Ollama Embeddings\ne.g. bge-m3]
    Embedder --> Repo
    Repo --> DB[(knowledge.db\nSQLite + FTS5 + Embeddings)]

    DB --> SearchEngine[Search / Graph Engine]
    SearchEngine --> API[md-api\nREST Server]
    SearchEngine --> CLI[md-search\nCLI Tool]

    DB --> HybridRetriever[Hybrid GraphRAG Retriever\nPlanner + FTS + Entities + Vectors + Graph + RRF]
    HybridRetriever --> ContextBuilder[Context Builder\nDedup + Secret Redaction + Budget]
    ContextBuilder --> AIAssistant[md-ai\nGrounded AI / RAG]
    Ollama[Local Ollama LLM\ne.g. qwen3:14b] <--> AIAssistant

    API --> AIAssistant
    Desktop[Desktop App\nTauri + Angular\napps/desktop] -->|HTTP 127.0.0.1| API
    Desktop -.->|runs as sidecars| IndexerService
    Client[Web / UI Client] --> API
    User[Terminal User] --> CLI
    User --> AIAssistant
    User --> Desktop
```

_(See [`../Hybrid_GraphRAG_DE.md`](../Hybrid_GraphRAG_DE.md) and [`../../md-ai.example.yaml`](../../md-ai.example.yaml) for detailed Hybrid GraphRAG architecture, configuration, and query-class walkthroughs)._
