<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Architecture Plan: Manual Indexing Control & Model Selection Before Initial Index

**Issue:** [#47](https://github.com/Zheng-Bote/md_indexer-searcher/issues/47)  
**Spec:** [spec.md](./spec.md)

## 1. Technical Design

### A. Rust Sidecar Manager (`apps/desktop/src-tauri/src/sidecar.rs`, `lib.rs`)

1. **States:**
   Add `Unindexed` to `BackendState` (`idle`, `unindexed`, `indexing`, `starting`, `ready`, `error`).
2. **Vault Index Detection:**
   A helper `has_existing_index(app, vault, legacy_db) -> bool` checks whether `<vault>/.md_indexer/md_indexer.db`, the user-data fallback DB (`<data_dir>/md-indexer/vaults/<hash>.db`), or the legacy DB exists on disk.
   Wait: note that `md-indexer.sdd` states:
   `MUST NOT access the SQLite database or the vault's Markdown files directly from client apps under apps/.`
   Instead of checking files inside the vault from Rust, or to keep all vault DB resolution in Go (`cmd/md-api`):
   Let's check how `cmd/md-api` resolves the DB!
   In `cmd/md-api/main.go`:
   - If `-db :memory:` is passed, `repository.NewSQLiteRepository(":memory:")` opens an in-memory SQLite database!
   - What if `md-api` has a flag `-allow-unindexed` (or falls back to `:memory:` when `vaultdb.ForReader` returns `vaultdb.ErrNoIndex`) and reports whether the vault is indexed? Or even simpler: `GET /health` or `GET /api/ai/models` returns `"indexed": true/false` or `md-api` starts with `-db :memory:` when no vault is indexed!
   Let's check `md-indexer.sdd` rule:
   `MUST NOT access the SQLite database or the vault's Markdown files directly from client apps under apps/.`
   If `cmd/md-api` itself handles missing vault index when `-allow-empty` (or by default when `ErrNoIndex` occurs, or via a flag) by opening `:memory:` and reporting `{"status":"ok","indexed":false}` on `/health` (vs `{"status":"ok","indexed":true}` when the vault DB exists):
   - Then the client app (`src-tauri`) **never** touches or stats `<vault>/.md_indexer/md_indexer.db`!
   - `cmd/md-api` resolves the vault DB using `vaultdb.ForReader(*vault, dataDir)` in Go:
     - If the vault index exists, `md-api` opens it and `/health` returns `{"status":"ok","indexed":true}`.
     - If no vault is given or `errors.Is(err, vaultdb.ErrNoIndex)` (when `-allow-unindexed` is passed by the desktop sidecar), `md-api` opens `:memory:` and `/health` returns `{"status":"ok","indexed":false}`!
   That completely respects `md-indexer.sdd` ("MUST NOT access the SQLite database or the vault's Markdown files directly from client apps under apps/")!

### B. Flow with `md-api -allow-unindexed`

1. **On Desktop App Start (or `apply_config` with `vault: Option<String>`):**
   - `apply_config` starts `md-api -allow-unindexed -ai` (with `-vault <vault>` if a vault is selected, plus `-embedding-model` and `MD_AI_ENV_FILE`).
   - `md-api` checks `vaultdb.ForReader`:
     - If a vault was provided and its index DB exists: `md-api` opens the DB -> `/health` returns `{"status":"ok","indexed":true}` -> Tauri sets `BackendState::Ready` with `api_base_url`.
     - If a vault was provided and `ErrNoIndex` is returned: `md-api` opens `:memory:` -> `/health` returns `{"status":"ok","indexed":false}` -> Tauri sets `BackendState::Unindexed` with `api_base_url`!
     - If no vault was provided (`vault` is empty): `md-api` opens `:memory:` -> `/health` returns `{"status":"ok","indexed":false}` -> Tauri sets `BackendState::Idle` with `api_base_url`!
2. **Model Discovery:**
   - Because `api_base_url` is set in `Idle`, `Unindexed`, and `Ready`, the Angular frontend can call `GET /api/ai/models` in all three states!
   - The user can see all local and cloud models, pick an answer model, and pick an embedding model *before* indexing starts.
3. **Triggering Indexing (`index_vault` command):**
   - When the user clicks **"Vault indexieren"** (in `Unindexed` state) or **"Neu indexieren"** (in `Ready` state), or changes the embedding model on an already indexed vault:
   - Tauri stops `md-api`, sets `BackendState::Indexing`, runs `md-indexer` with the selected vault and embedding model until `/health` responds `200`, and then starts `md-api` which now sees the indexed DB and enters `BackendState::Ready`.
   - If the vault is still `Unindexed` and the user changes the embedding model, it only saves the setting (no indexing started yet until the user clicks "Vault indexieren").
