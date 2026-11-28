<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Task Breakdown: Desktop Version & GitHub Release Update Check

**Spec:** [spec.md](./spec.md) · **Plan:** [plan.md](./plan.md)

## Tasks

### Task 1: Rust Version Check & Browser Opener (`apps/desktop/src-tauri`)
- [x] Create `src/version.rs` with `VersionStatus`, GitHub `/releases/latest` redirect parsing, semver comparison, caching (`VersionChecker`), and allowlisted `open_release_url`.
- [x] Register `VersionChecker`, `version_status`, and `open_release_url` in `src/lib.rs`.
- [x] Add unit tests in `src/version.rs` for tag extraction, version comparison, and URL allowlist validation.

### Task 2: Angular Header & Update Badge (`apps/desktop/src/app`)
- [x] Extend `BackendService` with `version` signal, asynchronous `version_status` lookup on startup, and `openRelease`.
- [x] Add `UpdateBadge` component in `workspace/backend-status.ts` and display current version + update badge in `app.ts`.
- [x] Add unit tests for version display and update badge click behavior.

### Task 3: Verification
- [x] Run `cargo test` in `apps/desktop/src-tauri`.
- [x] Run `npm test` and `npm run build` in `apps/desktop`.
