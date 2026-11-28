<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Feature Specification: Desktop Version & GitHub Release Update Check

**Status:** Implemented (`/speckit.implement`)

## 1. Feature Intent

Show the currently running application version in the desktop app header and asynchronously check once on startup whether a newer release is available on GitHub (`releases/latest`), displaying a clickable update badge that opens the release page in the system default browser without hitting the 60 req/hr unauthenticated GitHub REST API rate limit.

## 2. User Scenarios

- **Scenario 1 — Current Version Display:**
  The user opens the desktop app. The header displays `md-indexer v0.5.0` immediately on startup, even before a vault is selected.
- **Scenario 2 — Newer Version Available on GitHub:**
  The app runs version `0.5.0` and GitHub's latest release is `v0.6.0`. After the asynchronous startup check completes, a clickable badge `Neuere Version v0.6.0 verfügbar` appears in the header next to the backend status badge. Clicking the badge opens `https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0` in the system default browser.
- **Scenario 3 — Up to Date:**
  The app runs version `0.5.0` and GitHub's latest release is `v0.5.0` (or older). Only `md-indexer v0.5.0` is shown in the header; no update badge is displayed.
- **Scenario 4 — Offline / No Release Published / Network Error:**
  The user is offline or GitHub does not redirect to a release tag. The startup check fails silently without blocking the UI or showing error toasts; `md-indexer v0.5.0` continues to be displayed.

## 3. Requirements (EARS Syntax)

1. **Current Version in Header:**
   **WHEN** the desktop app starts, **THE SYSTEM SHALL** display the packaged application version (`v<version>`) next to the `md-indexer` title in the header.
2. **Asynchronous Rate-Limit-Safe Startup Check:**
   **WHEN** the desktop app starts, **THE SYSTEM SHALL** asynchronously check `https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest` once per application run via its web redirect (`/releases/tag/<tag>`) rather than `api.github.com`, and cache the result in memory for the lifetime of the app process.
3. **Semantic Version Comparison:**
   **WHEN** the latest release tag is resolved, **THE SYSTEM SHALL** compare the semantic version against the running application version (ignoring a leading `v` prefix) and mark an update as available only when the latest release is strictly newer.
4. **Update Badge Display:**
   **WHERE** a newer release is available, **THE SYSTEM SHALL** render a clickable badge `Neuere Version v<latest> verfügbar` in the header.
5. **Open Release in System Browser:**
   **WHEN** the user clicks the update badge, **THE SYSTEM SHALL** open the corresponding GitHub release URL in the system default browser after validating that the URL points to `https://github.com/Zheng-Bote/md_indexer-searcher/releases/`.
6. **Silent Failure on Network Errors:**
   **IF** the release check fails or times out, **THEN THE SYSTEM SHALL** omit the update badge without interrupting normal operation.

## 4. Non-Goals

- Automatic binary self-updating or downloading installers in the background.
- Polling GitHub periodically after startup.
- Widening WebView Content Security Policy (`connect-src`) or frontend HTTP capabilities to external domains.

## 5. Scope & Affected Components

- `apps/desktop/src-tauri/src/version.rs`: Version check state, GitHub `/releases/latest` redirect resolution, semantic version comparison, and restricted release URL opener.
- `apps/desktop/src-tauri/src/lib.rs`: Register `version_status` and `open_release_url` Tauri commands and `VersionChecker` state.
- `apps/desktop/src/app/core/backend.service.ts`: Expose `versionStatus` signal and `openRelease()` bridge methods.
- `apps/desktop/src/app/workspace/backend-status.ts`: Render the clickable update badge when a newer version is available.
- `apps/desktop/src/app/app.ts`: Display `v<current>` in the header alongside `<app-update-badge />` and `<app-backend-badge />`.

## 6. SpecDD Architecture Alignment (Drift Control)

- [x] **Architecture:** Client app enhancement in `apps/desktop` only; no direct vault or SQLite database access.
- [x] **Security:** WebView CSP remains restricted to `ipc:`; outbound HTTPS check and URL validation happen in the Rust shell; only `https://github.com/Zheng-Bote/md_indexer-searcher/releases/` URLs can be opened.
- [x] **Standards:** SPDX headers (`Apache-2.0`) and English source comments/documentation across all files.

## 7. Acceptance Criteria

- [x] Header displays current version (`v0.5.0`).
- [x] Update badge is shown when GitHub reports a newer release and hidden when up to date or unreachable.
- [x] Clicking the update badge invokes the release opener with the release URL.
- [x] `cargo test`, `npm test`, and `npm run build` pass.
