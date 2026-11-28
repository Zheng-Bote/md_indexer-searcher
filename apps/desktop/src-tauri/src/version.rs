// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

//! Asynchronous startup version check against GitHub's `/releases/latest` web redirect.
//!
//! Using the web redirect (`https://github.com/<owner>/<repo>/releases/latest` ->
//! `.../releases/tag/vX.Y.Z`) avoids the unauthenticated 60 requests/hour rate limit
//! of `api.github.com`. The result is cached for the lifetime of the app process.

use std::time::Duration;

use serde::Serialize;
use tauri::AppHandle;
use tauri_plugin_http::reqwest;
use tauri_plugin_http::reqwest::redirect::Policy;
use tauri_plugin_shell::ShellExt;
use tokio::sync::OnceCell;

const REPO_RELEASES_PREFIX: &str = "https://github.com/Zheng-Bote/md_indexer-searcher/releases/";
const LATEST_RELEASE_URL: &str =
    "https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest";
const RELEASE_TAG_PREFIX: &str =
    "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/";
const CHECK_TIMEOUT: Duration = Duration::from_secs(5);

/// Current app version and optional latest GitHub release information.
#[derive(Clone, Serialize, PartialEq, Eq, Debug)]
#[serde(rename_all = "camelCase")]
pub struct VersionStatus {
    pub current: String,
    pub latest: Option<String>,
    pub update_available: bool,
    pub release_url: Option<String>,
}

impl VersionStatus {
    pub fn current_only(current: String) -> Self {
        Self {
            current,
            latest: None,
            update_available: false,
            release_url: None,
        }
    }
}

/// Caches the GitHub release check so at most one network request runs per application session.
#[derive(Default)]
pub struct VersionChecker {
    cached: OnceCell<VersionStatus>,
}

impl VersionChecker {
    pub async fn check(&self, current: String) -> VersionStatus {
        self.cached
            .get_or_init(|| async move { fetch_version_status(current).await })
            .await
            .clone()
    }
}

/// Validates and opens a GitHub release URL in the system default browser.
pub fn open_release(app: &AppHandle, url: &str) -> Result<(), String> {
    if !is_allowed_release_url(url) {
        return Err("disallowed release URL".to_string());
    }
    #[allow(deprecated)]
    app.shell()
        .open(url, None)
        .map_err(|e| format!("failed to open browser: {e}"))
}

async fn fetch_version_status(current: String) -> VersionStatus {
    let client = match reqwest::Client::builder()
        .redirect(Policy::none())
        .timeout(CHECK_TIMEOUT)
        .user_agent(format!("md-indexer-desktop/{current}"))
        .build()
    {
        Ok(c) => c,
        Err(_) => return VersionStatus::current_only(current),
    };

    let response = match client.head(LATEST_RELEASE_URL).send().await {
        Ok(resp) => resp,
        Err(_) => return VersionStatus::current_only(current),
    };

    let location = response
        .headers()
        .get(reqwest::header::LOCATION)
        .and_then(|v| v.to_str().ok());

    match location.and_then(|loc| resolve_from_location(&current, loc)) {
        Some(status) => status,
        None => VersionStatus::current_only(current),
    }
}

/// Builds a `VersionStatus` from the `Location` header returned by `/releases/latest`.
fn resolve_from_location(current: &str, location: &str) -> Option<VersionStatus> {
    let (tag, release_url) = parse_release_location(location)?;
    let latest = normalize_version(&tag).to_string();
    if latest.is_empty() {
        return None;
    }
    let update_available = is_newer_version(current, &latest);
    Some(VersionStatus {
        current: normalize_version(current).to_string(),
        latest: Some(latest),
        update_available,
        release_url: Some(release_url),
    })
}

/// Extracts `(tag, canonical_url)` from an absolute or relative GitHub release tag redirect.
fn parse_release_location(location: &str) -> Option<(String, String)> {
    let tag_part = if let Some(rest) = location.strip_prefix(RELEASE_TAG_PREFIX) {
        rest
    } else if let Some(rest) =
        location.strip_prefix("/Zheng-Bote/md_indexer-searcher/releases/tag/")
    {
        rest
    } else {
        return None;
    };

    let tag = tag_part.split(['/', '?', '#']).next()?.trim();
    if tag.is_empty()
        || !tag
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '.' | '-' | '_'))
    {
        return None;
    }
    let url = format!("{RELEASE_TAG_PREFIX}{tag}");
    Some((tag.to_string(), url))
}

fn normalize_version(version: &str) -> &str {
    let trimmed = version.trim();
    trimmed
        .strip_prefix('v')
        .or_else(|| trimmed.strip_prefix('V'))
        .unwrap_or(trimmed)
}

#[derive(PartialEq, Eq, Debug)]
struct SemVer<'a> {
    major: u64,
    minor: u64,
    patch: u64,
    prerelease: Option<&'a str>,
}

fn parse_semver(version: &str) -> Option<SemVer<'_>> {
    let cleaned = normalize_version(version);
    let without_build = cleaned.split('+').next()?;
    let (core, prerelease) = match without_build.split_once('-') {
        Some((c, pre)) => (c, Some(pre)),
        None => (without_build, None),
    };
    let mut parts = core.split('.');
    let major = parts.next()?.parse().ok()?;
    let minor = parts.next().unwrap_or("0").parse().ok()?;
    let patch = parts.next().unwrap_or("0").parse().ok()?;
    if parts.next().is_some() {
        return None;
    }
    Some(SemVer {
        major,
        minor,
        patch,
        prerelease,
    })
}

/// Returns true when `latest` is strictly newer than `current` according to semver rules.
fn is_newer_version(current: &str, latest: &str) -> bool {
    let (Some(cur), Some(lat)) = (parse_semver(current), parse_semver(latest)) else {
        return false;
    };
    match (lat.major, lat.minor, lat.patch).cmp(&(cur.major, cur.minor, cur.patch)) {
        std::cmp::Ordering::Greater => true,
        std::cmp::Ordering::Less => false,
        std::cmp::Ordering::Equal => match (cur.prerelease, lat.prerelease) {
            // A stable release (no prerelease) is newer than a prerelease of the same version.
            (Some(_), None) => true,
            (None, Some(_)) | (None, None) => false,
            (Some(c_pre), Some(l_pre)) => l_pre > c_pre,
        },
    }
}

/// Only allows opening URLs under this repository's GitHub releases path.
fn is_allowed_release_url(url: &str) -> bool {
    let Some(rest) = url.strip_prefix(REPO_RELEASES_PREFIX) else {
        return false;
    };
    !rest.is_empty()
        && !rest.contains("..")
        && rest
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '/' | '.' | '-' | '_'))
}

#[cfg(test)]
mod tests {
    use super::{
        VersionStatus, is_allowed_release_url, is_newer_version, parse_release_location,
        resolve_from_location,
    };

    #[test]
    fn parses_github_release_location_headers() {
        assert_eq!(
            parse_release_location(
                "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0"
            ),
            Some((
                "v0.6.0".to_string(),
                "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0".to_string()
            ))
        );
        assert_eq!(
            parse_release_location("/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.1"),
            Some((
                "v0.6.1".to_string(),
                "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.1".to_string()
            ))
        );
        // If no release exists, GitHub redirects to /releases, which must return None.
        assert_eq!(
            parse_release_location("https://github.com/Zheng-Bote/md_indexer-searcher/releases"),
            None
        );
        assert_eq!(
            parse_release_location("https://evil.example/releases/tag/v0.6.0"),
            None
        );
    }

    #[test]
    fn compares_semantic_versions() {
        assert!(is_newer_version("0.5.0", "0.6.0"));
        assert!(is_newer_version("v0.5.0", "v0.5.1"));
        assert!(is_newer_version("0.5.0", "1.0.0"));
        assert!(is_newer_version("0.5.0-rc.1", "0.5.0"));
        assert!(!is_newer_version("0.5.0", "0.5.0"));
        assert!(!is_newer_version("0.5.0", "0.4.9"));
        assert!(!is_newer_version("0.5.0", "0.5.0-rc.1"));
        assert!(!is_newer_version("0.5.0", "not-a-version"));
    }

    #[test]
    fn resolves_status_from_redirect_location() {
        assert_eq!(
            resolve_from_location(
                "0.5.0",
                "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0"
            ),
            Some(VersionStatus {
                current: "0.5.0".to_string(),
                latest: Some("0.6.0".to_string()),
                update_available: true,
                release_url: Some(
                    "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0"
                        .to_string()
                ),
            })
        );
        assert_eq!(
            resolve_from_location(
                "0.5.0",
                "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.5.0"
            ),
            Some(VersionStatus {
                current: "0.5.0".to_string(),
                latest: Some("0.5.0".to_string()),
                update_available: false,
                release_url: Some(
                    "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.5.0"
                        .to_string()
                ),
            })
        );
    }

    #[test]
    fn validates_allowed_release_urls() {
        assert!(is_allowed_release_url(
            "https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0"
        ));
        assert!(is_allowed_release_url(
            "https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest"
        ));
        assert!(!is_allowed_release_url(
            "https://github.com/Zheng-Bote/md_indexer-searcher/releases/"
        ));
        assert!(!is_allowed_release_url(
            "https://github.com/other/repo/releases/tag/v0.6.0"
        ));
        assert!(!is_allowed_release_url("javascript:alert(1)"));
    }
}
