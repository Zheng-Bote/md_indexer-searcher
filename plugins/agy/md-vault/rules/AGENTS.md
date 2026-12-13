# md-vault MCP Plugin Rules

- Indexed Markdown vaults exposed by the `md-vault` MCP server are strictly read-only knowledge sources.
- Prefer `vault_retrieve` (or `vault_search` for exact keywords) followed by `vault_document` (with `section` filtering for large books/notes) instead of scanning vault files directly on disk.
- Always cite the vault document path, heading/section, and original `source.name` (when available) for claims grounded in vault content.
