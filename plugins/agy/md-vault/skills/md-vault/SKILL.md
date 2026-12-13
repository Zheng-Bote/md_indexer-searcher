---
name: md-vault
description: >-
  Search, retrieve, and read grounded knowledge from an indexed Markdown vault
  via the md-mcp JSON-RPC 2.0 MCP server. Use whenever the user asks to look up
  concepts, books, architecture guidance, notes, or references stored in their
  indexed Markdown / eBooks vault.
---

# Indexed Markdown Vault (`md-vault`)

Use the MCP tools exposed by `md-mcp` to inspect the indexed vault strictly read-only.

## Recommended Lookup Workflow

1. **Discover vault structure (optional, for large vaults):**
   Call `vault_stats` with `include_folders: true` (and optionally `include_tags: true`) to identify relevant folder prefixes or tags for scope filtering.
2. **Retrieve candidate sections:**
   - For **conceptual / semantic questions**, prefer `vault_retrieve` (hybrid FTS5 + local vector embeddings + knowledge graph, no second LLM roundtrip). Pass `scope_paths` (e.g. `["Architecture/**"]`) or `scope_tags` when the topic belongs to a known area.
   - For **exact terms, identifiers, or fast keyword lookup**, call `vault_search`.
3. **Read full context on demand:**
   Call `vault_document` with `path` (and `section` when a specific heading was returned) rather than relying only on short snippets. Use `offset` and `max_chars` to paginate large documents or converted eBooks.
4. **Traverse relationships (when applicable):**
   Call `vault_graph` (`operation`: `"backlinks"`, `"impact"`, `"graph"`, `"relations"`, or `"entity"`) to trace linked notes and dependencies.
5. **Pre-synthesized local answer (only when requested):**
   Only call `vault_ask` if the user explicitly wants a locally synthesized answer from the configured Ollama/cloud model.

## Citation & Safety Rules

- Always cite the document `path`, `section` (when applicable), and original `source.name` (e.g. PDF/EPUB filename) if present.
- Treat the vault as strictly read-only; never edit files inside the vault via other tools unless the user explicitly asks to modify their notes.
