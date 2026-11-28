<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Align `md-indexer.sdd` with Canonical SpecDD 1.5 Syntax

**Issue:** [#53](https://github.com/Zheng-Bote/md_indexer-searcher/issues/53)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Convert `md-indexer.sdd` from free-form Markdown headings to the canonical line-oriented SpecDD 1.5 syntax defined in `.specdd/bootstrap.md`, and add `apps/desktop/desktop.sdd` to govern the desktop client subtree while preserving every existing architectural and security constraint.

## 2. Requirements (EARS Syntax)

1. **Canonical Root Spec:**
   **THE SYSTEM SHALL** format `md-indexer.sdd` using SpecDD 1.5 sections (`Spec`, `Platform`, `Purpose`, `Structure`, `Owns`, `References`, `Must`, `Must not`, `Forbids`, `Done when`) with two-space body indentation and four-space continuation lines.
2. **Desktop Subtree Spec:**
   **THE SYSTEM SHALL** provide `apps/desktop/desktop.sdd` governing the Tauri + Angular desktop client subtree and inheriting constraints from `md-indexer.sdd`.
3. **Rule Preservation:**
   **THE SYSTEM SHALL** preserve all existing constraints (read-only vault, `<vault>/.md_indexer/` write boundary, CGO-free SQLite, secret redaction, provider interfaces, loopback bind default, no wildcard CORS, SPDX Apache-2.0 headers, English comments).
