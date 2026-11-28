<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Task Breakdown: Manual Indexing Control & Model Selection Before Initial Index

**Issue:** [#47](https://github.com/Zheng-Bote/md_indexer-searcher/issues/47)  
**Spec:** [spec.md](./spec.md) · **Plan:** [plan.md](./plan.md)

## Tasks

### Task 1: Go `md-api` Discovery Mode (`cmd/md-api`, `internal/api/rest`)
- [x] Add `-allow-unindexed` flag to `cmd/md-api`: when `-db` is empty and no vault is given or `vaultdb.ForReader` returns `vaultdb.ErrNoIndex`, fall back to `:memory:` and mark the server as unindexed (`server.WithIndexed(false)`).
- [x] Include `"indexed": true|false` in `GET /health` response (`{"status":"ok","indexed":true}`).
- [x] Add unit tests in `cmd/md-api/main_test.go` and `internal/api/rest/server_test.go`.

### Task 2: Tauri Sidecar Manager (`apps/desktop/src-tauri`)
- [x] Add `BackendState::Unindexed`.
- [x] Update `apply_config` to accept `vault: Option<String>` and start `md-api -allow-unindexed` without automatically running `md-indexer`; transition to `Ready` (when `/health` reports `"indexed":true`), `Unindexed` (when `vault` is set and `"indexed":false`), or `Idle` (when `vault` is `None`).
- [x] Add `index_vault` Tauri command that runs `md-indexer` followed by `md-api`.
- [x] Update Rust unit tests in `sidecar.rs`.

### Task 3: Angular Frontend (`apps/desktop/src/app`)
- [x] Update `BackendService` and `WorkspaceService`: expose `apiBaseUrl` whenever `status().apiBaseUrl` is non-null; add `indexVault()` and `unindexed` computed signal; start `applyConfig` on `init()` even without a vault so models load immediately; only auto-reindex on embedding model change when the vault is already `ready`.
- [x] Update `VaultPicker` with "Vault indexieren" / "Neu indexieren" button and `BackendNotice` / `BackendBadge` with the `unindexed` ("Nicht indexiert") state.
- [x] Update and add unit tests in `workspace.service.spec.ts`.
