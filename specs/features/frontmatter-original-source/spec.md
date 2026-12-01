<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Original Source File from Frontmatter `source` (Desktop / md-api)

**Issue:** [#78](https://github.com/Zheng-Bote/md_indexer-searcher/issues/78)  
**Status:** Implemented

## 1. Feature Intent

Markdown documents converted from an original file (PDF, EPUB, MOBI, …) reference it via the `source` frontmatter attribute (e.g. `source: "../All_about_Microservices.pdf"`). md-api resolves it, and the desktop app shows the original file name in parentheses in source lists and search hits, and links it in the Markdown viewer to open it with the OS default application.

## 2. Requirements (EARS Syntax)

1. **Resolution (`internal/docsource`):** **WHERE** a document has a `source` frontmatter value, **THE SYSTEM SHALL** resolve it relative to the Markdown file's folder (absolute paths unchanged; targets outside the vault allowed) into `name`, `path`, `exists` (regular file) and `openable` (exists and file type on the allowlist). One pair of quotes left inside the value (Obsidian stores a typed `"path"` as `'"path"'`) is stripped. The file is only stat'ed, never read or served.
2. **URLs:** **WHERE** `source` is an `http(s)://` URL, **THE SYSTEM SHALL** return it as `url` with `exists` and `openable` set, without file system checks.
3. **API:** **THE SYSTEM SHALL** include a `source` object (`raw`, `name`, `path`|`url`, `exists`, `openable`) in `GET /api/document`, in every hit of `GET /api/search`, and in every `SourceCitation` of `POST /api/ai/ask` / `/api/ai/ask/stream`, and omit it for documents without `source`.
4. **Source lists:** **WHERE** a citation or search hit has a `source`, **THE SYSTEM SHALL** show `(<name>)` after the document name, or `(<name>, nicht gefunden)` when the file does not exist.
5. **Viewer link:** **WHEN** a document with an openable `source` is shown in `DocumentViewer`, **THE SYSTEM SHALL** show "Originalquelle: <name>" as a button that opens the file/URL via the Tauri command `open_source`; non-openable sources are shown as text with the reason.
6. **Security:** **THE SYSTEM SHALL** re-check in Rust (`open_source`) that the target is an http(s) URL or an existing absolute regular file with an allowlisted extension (pdf, epub, mobi, azw, azw3, djvu, doc, docx, odt, rtf, ppt, pptx, odp, html, htm, txt) and never open executables.
7. **CLI:** **THE SYSTEM SHALL** append the original source in parentheses to sources printed by `md-ai` and to `md-search search` hits.

## 3. Decisions

- Only the frontmatter key `source` (fixed, not configurable, single string value).
- Opening is delegated to the OS; md-api does not stream original files.

## 4. Known Limitation

- Frontmatter must be valid YAML. `"source":"…"` without a space after the colon is only valid inside a flow mapping (`{"source":"…"}`); otherwise goldmark-meta discards the whole frontmatter block of that file.
