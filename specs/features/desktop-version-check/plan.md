<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Architecture Plan: Desktop Version & GitHub Release Update Check

**Spec:** [spec.md](./spec.md)

## 1. Architectural Alignment (`md-indexer.sdd`)

- **WebView Isolation:** The WebView CSP (`connect-src ipc: http://ipc.localhost`) and `capabilities/default.json` (`http://127.0.0.1:*`) remain untouched. All external communication happens inside a dedicated Rust module (`src-tauri/src/version.rs`).
- **Rate-Limit Avoidance:** Instead of querying `https://api.github.com/repos/Zheng-Bote/md_indexer-searcher/releases/latest` (which is subject to GitHub's 60 req/hr per-IP unauthenticated REST limit), the Rust command sends an HTTP request to `https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest` with redirect disabled (or inspects the `Location` header / final URL) to extract `<tag>` from `/releases/tag/<tag>`.
- **Single Check per Run:** `VersionChecker` caches the resolved `VersionStatus` in a `tokio::sync::OnceCell` (or `Mutex<Option<VersionStatus>>`) so even if the frontend reloads, only one request is made per app session.
- **Strict URL Allowlist:** `open_release_url` validates that the target URL starts with `https://github.com/Zheng-Bote/md_indexer-searcher/releases/` before passing it to `tauri_plugin_shell::ShellExt::open`.

## 2. Technical Design

### A. Rust (`apps/desktop/src-tauri/src/version.rs`, `lib.rs`)

1. **Types:**
   ```rust
   #[derive(Clone, Serialize, PartialEq, Eq, Debug)]
   #[serde(rename_all = "camelCase")]
   pub struct VersionStatus {
       pub current: String,
       pub latest: Option<String>,
       pub update_available: bool,
       pub release_url: Option<String>,
   }
   ```
2. **Redirect Resolution:**
   - Use `tauri_plugin_http::reqwest::Client::builder().redirect(Policy::none()).timeout(Duration::from_secs(5)).user_agent(...).build()` to issue a `HEAD` (or `GET`) request to `https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest`.
   - When GitHub responds with `301`/`302`/`303`/`307`/`308` and a `Location` header ending in `/releases/tag/<tag>`, extract `<tag>`, normalize the version (`strip_prefix('v')`), compare semver tuples `(major, minor, patch)` (with pre-release awareness), and construct `VersionStatus`.
   - Any network error, non-redirect (e.g. when no release exists yet), or invalid tag returns `VersionStatus { current, latest: None, update_available: false, release_url: None }`.
3. **Browser Opener:**
   - `open_release_url(app, url)`: verifies `is_allowed_release_url(&url)` (`https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/...` or `/releases/latest`) and calls `app.shell().open(url, None)`.

### B. Angular Frontend (`apps/desktop/src/app`)

1. **`BackendService` (`core/backend.service.ts`):**
   - `VersionStatus` interface (`current`, `latest`, `updateAvailable`, `releaseUrl`).
   - `_version = signal<VersionStatus | null>(null)` and `version = this._version.asReadonly()`.
   - In `init()`, fire `void this.checkVersion()` asynchronously without blocking `backend_status` or `applyConfig`.
   - `openRelease(url: string): Promise<void>` invokes `open_release_url`.
2. **Header & Badge (`workspace/backend-status.ts`, `app.ts`):**
   - `App` header shows `md-indexer` and, when `version()` is available, `v{{ version.current }}` in muted text.
   - `UpdateBadge` (`app-update-badge`) renders a clickable badge button `Neuere Version v{{ latest }} verfügbar` when `version()?.updateAvailable` is true, calling `openRelease()` on click.
