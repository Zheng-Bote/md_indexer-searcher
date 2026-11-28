<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Manual Indexing Control & Model Selection Before Initial Index (Desktop)

**Issue:** [#47](https://github.com/Zheng-Bote/md_indexer-searcher/issues/47)  
**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Previously, selecting a vault or starting the desktop app with a saved vault immediately launched `md-indexer` and blocked model discovery until the initial index pass finished (`md-api` only started after `md-indexer` was healthy, and `md-api` exited on startup if no vault index existed yet).

This feature decouples model discovery from vault indexing so users can:
1. Inspect and choose their answer model and embedding model immediately on app start (even before selecting or indexing a vault).
2. Explicitly trigger initial vault indexing via a button ("Vault indexieren") after selecting their preferred embedding model.
3. Explicitly trigger re-indexing ("Neu indexieren" / after changing the embedding model) when desired.

## 2. User Scenarios

- **Scenario 1 — First Start Without a Vault:**
  The user starts the desktop app for the first time. `md-api` starts immediately in in-memory discovery mode (`:memory:`), so the user can already see and select local Ollama and cloud models. The status badge shows `Kein Vault`.
- **Scenario 2 — Selecting an Unindexed Vault:**
  The user selects a new vault folder that has not been indexed yet. The app does not start `md-indexer` automatically. Instead, the status shows `Nicht indexiert` (`unindexed`), the user can still adjust the embedding model, and a button "Vault indexieren" starts `md-indexer` and then `md-api` on the vault database.
- **Scenario 3 — Startup With an Already Indexed Vault:**
  The user reopens the app with a vault that already has an index database (`<vault>/.md_indexer/md_indexer.db` or fallback). The app starts `md-api` directly against the existing database (and `md-indexer` in watch/incremental mode only when requested via "Neu indexieren"), or transitions to `ready` immediately without forcing an automatic blocking full re-index first.
- **Scenario 4 — Switching the Embedding Model or Re-Indexing:**
  When the user changes the embedding model on a selected vault (or clicks "Neu indexieren"), the app runs `md-indexer` with the selected embedding model so missing section embeddings and file changes are indexed, then restarts `md-api` with the updated embedding configuration.

## 3. Requirements (EARS Syntax)

1. **Discovery Mode in `md-api`:**
   **WHEN** `md-api` starts without an existing vault index database (or with `-db :memory:`), **THE SYSTEM SHALL** open an in-memory SQLite database so `GET /api/ai/models` and `/health` work before any vault is indexed.
2. **Immediate Model Discovery on App Start:**
   **WHEN** the desktop app starts without an indexed vault, **THE SYSTEM SHALL** start `md-api -db :memory: -ai` in the background and load the available models into the model selectors.
3. **No Automatic Initial Indexing on Vault Selection:**
   **WHEN** the user selects a vault that has no index database yet, **THE SYSTEM SHALL** transition to the `unindexed` state without running `md-indexer` automatically, keeping model selection enabled and presenting a "Vault indexieren" action.
4. **Explicit Indexing Action:**
   **WHEN** the user clicks "Vault indexieren" (or "Neu indexieren"), **THE SYSTEM SHALL** run `md-indexer` for the selected vault with the chosen embedding model and start `md-api` against the vault database once indexing completes.
5. **Re-Indexing on Embedding Model Change:**
   **WHEN** the user changes the embedding model while a vault is already indexed (`ready`), **THE SYSTEM SHALL** run `md-indexer` with the new embedding model to compute missing section embeddings and restart `md-api`.

## 4. Scope & Affected Components

- `apps/desktop/src-tauri/src/sidecar.rs`:
  - Add `BackendState::Unindexed`.
  - Start `md-api -db :memory: -ai` when no vault is selected or when the selected vault has no index database yet, so `api_base_url` is always available for `/api/ai/models`.
  - When a vault already has an index database (`<vault>/.md_indexer/md_indexer.db`, fallback, or legacy DB), `apply_config(..., run_indexer: false)` starts `md-api` directly against that database without running `md-indexer` first.
  - Add `index_vault` command (`apply_config(..., run_indexer: true)`) that runs `md-indexer` (computing any missing embeddings) and then `md-api`.
- `apps/desktop/src-tauri/src/lib.rs`: Expose `index_vault` Tauri command.
- `apps/desktop/src/app/core/backend.service.ts`: Add `'unindexed'` to `BackendState`, expose `indexVault(config)` and `canListModels` (`apiBaseUrl` available in both `'ready'` and `'unindexed'` / `'idle'`).
- `apps/desktop/src/app/workspace/workspace.service.ts`:
  - Load models whenever `apiBaseUrl()` is set (including `idle` and `unindexed`).
  - `init()` and `selectVault()` call `applyConfig` (which does not auto-index unindexed vaults); `selectEmbeddingModel()` on an indexed vault triggers `indexVault()` so the new embedding model is indexed; `indexVault()` is exposed for the manual button.
- `apps/desktop/src/app/workspace/vault-picker.ts`, `backend-status.ts`:
  - Show "Vault indexieren" (when `unindexed`) / "Neu indexieren" (when `ready`) button in `VaultPicker` and a clear notice in `BackendNotice` when `unindexed`.

## 5. SpecDD Architecture Alignment (Drift Control)

- [x] **Architecture:** Layering is maintained; the desktop app still talks to `md-api` over HTTP only.
- [x] **Read-Only Vault:** Markdown files are never modified; `<vault>/.md_indexer/` is only created when the user explicitly starts indexing.
- [x] **Standards:** SPDX headers (`Apache-2.0`) and English comments/documentation.
