# SQLite Storage & Search Physical Schema

_Database Schema · Diagram Design_

![ERD](erd.svg)

## Data Model & ER Diagram (SQLite & FTS5)

```mermaid
erDiagram
    documents ||--o{ sections : "contains"
    sections ||--o| section_embeddings : "embedded as"
    documents ||--o{ links : "source"
    documents ||--o{ document_tags : "has"
    tags ||--o{ document_tags : "has"
    documents ||--o{ metadata : "has"

    entity_types ||--o{ entities : "types"
    entities ||--o{ entity_properties : "has"
    entities ||--o{ entity_relations : "source"
    entities ||--o{ entity_relations : "target"

    documents {
        string id PK
        string path
        string title
        string hash
        datetime modified_at
        datetime indexed_at
        string markdown
    }
    sections {
        string id PK
        string document_id FK
        string heading
        int level
        text content
    }
    section_embeddings {
        string section_id PK
        blob embedding
        int dimensions
        string model
        string content_hash
        datetime created_at
    }
    links {
        string source_document_id FK
        string target_document_id FK
    }
    tags {
        string id PK
        string name
    }
    document_tags {
        string document_id FK
        string tag_id FK
    }
    metadata {
        string document_id FK
        string key
        string value
    }
    entity_types {
        string id PK
        string name
    }
    entities {
        string id PK
        string type_id FK
        string name
    }
    entity_properties {
        string entity_id FK
        string property_key
        string property_value
    }
    entity_relations {
        string source_entity_id FK
        string target_entity_id FK
        string relation_type
    }
```

`documents.id` is the SHA-256 of the note's path relative to the vault root, so every file is its own document even when several notes have identical content; `documents.hash` is the SHA-256 of the content and detects changes after an `os.Stat` modification-time prefilter (`documents.modified_at`). Section IDs are `<document id>-<heading>`; a repeated heading or an oversized section (>1,800 runes, split at paragraph/sentence boundaries with 200-rune overlap) gets `#2`, `#3`, … while keeping `heading` unchanged. Renaming or moving a note removes the old document and indexes the new one; the file watcher debounces rapid save bursts and dynamically watches newly created subdirectories.
