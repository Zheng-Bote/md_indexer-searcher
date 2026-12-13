<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: MCP Server (`md-mcp`) & Antigravity Plugin

**Issue:** [#128](https://github.com/Zheng-Bote/md_indexer-searcher/issues/128)  
**Status:** In Progress

## 1. Feature Intent

Expose an indexed Markdown vault to AI coding agents (Antigravity `agy`, Claude Code, OpenCode) over the **Model Context Protocol (MCP, JSON-RPC 2.0)** via a dedicated `md-mcp` binary and a ready-to-install `agy` plugin template (`plugins/agy/md-vault/`). Because `md-mcp` keeps a read-only SQLite connection open across requests, agents avoid per-query cold starts on large vaults while reusing the existing search, graph, and hybrid GraphRAG retrieval layers without duplicating logic.

## 2. Requirements (EARS Syntax)

1. **Stdio Transport (Default):** **THE SYSTEM SHALL** run `md-mcp` over JSON-RPC 2.0 Stdio (`stdin`/`stdout`) by default and direct all diagnostic logs strictly to `stderr`.
2. **Streamable HTTP Transport (Optional):** **WHERE** `--http` is enabled, **THE SYSTEM SHALL** serve MCP Streamable HTTP (`POST`/`GET`/`DELETE` on `/mcp` plus `GET /health`) bound to `127.0.0.1` by default via `internal/netaddr`, log a warning if bound to a non-loopback interface, and emit no wildcard CORS headers.
3. **Read-Only Access:** **THE SYSTEM SHALL** open the SQLite index strictly read-only (`vaultdb.ReadOnlyDSN`), never run schema migrations or create indexes, and never write inside the vault.
4. **Configuration:** **THE SYSTEM SHALL** resolve the database from `--db` or `--vault` (default `.`) and load `~/.config/md-indexer/ai.yaml`, `./md-ai.yaml`, `MD_AI_CONFIG`, and `MD_AI_*` environment variables consistently with `md-ai` and `md-api`.
5. **Secret Redaction:** **THE SYSTEM SHALL** apply `contextbuilder.RedactSecrets` to vault content returned by `vault_search`, `vault_retrieve`, `vault_document`, and `vault_ask`.
6. **Tools:** **THE SYSTEM SHALL** expose the following read-only MCP tools:
   - `vault_stats`: vault counts (`documents`, `sections`, `entities`, `links`, `embedded_sections`, `embedding_model`), optional folder list (`include_folders`), and optional tag list (`include_tags`, `min_documents`).
   - `vault_search`: FTS5 full-text search with optional `limit` and redacted snippets.
   - `vault_retrieve`: hybrid GraphRAG retrieval (`RetrieveOnly`) with optional `scope_paths`, `scope_tags`, and `mode`, returning ranked sources, redacted snippets/context blocks, plan metadata, and gaps without calling a second LLM.
   - `vault_document`: load an indexed document by `path` or wikilink `title` (`from` optional), with optional `section` filter, `offset`, and `max_chars` truncation, always redacted.
   - `vault_graph`: traverse `backlinks`, `impact`, `graph` (dependency tree), or `relations` for a document/entity name.
   - `vault_ask`: grounded answer using the configured local or explicitly selected cloud LLM, with optional `scope_paths`, `scope_tags`, `mode`, `provider`, and `model`.
7. **Antigravity Plugin:** **THE SYSTEM SHALL** ship an `agy` plugin template in `plugins/agy/md-vault/` (`plugin.json`, `mcp_config.json`, `skills/md-vault/SKILL.md`, `rules/AGENTS.md`) and `Makefile` targets (`mcp`, `install-agy-plugin`).
8. **Standards:** **THE SYSTEM SHALL** use the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk`), remain CGO-free (`modernc.org/sqlite`), hold no global application state, and include `Apache-2.0` SPDX headers and unit tests.

## 3. Decisions

- Default transport is Stdio (JSON-RPC 2.0) so `agy` manages the process lifecycle without opening a port; `--http` enables Streamable HTTP on `127.0.0.1:8082` (configurable via `-host` / `-port`).
- `repository.NewReadOnlySQLiteRepository` is added alongside `NewSQLiteRepository` so read-only readers (`md-mcp`) never run `migrate(db)` against a read-only database.
- `assistant.RetrieveOnlyWith` accepts per-request `Scope` and `ModeID` so `vault_retrieve` honors scope filters safely without mutating shared `Assistant` state.
