// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

//! Opens the original source of a Markdown document (frontmatter `source`) with the OS default
//! application. The file is never read by the app; only its type and existence are checked.

use std::path::Path;

use tauri::AppHandle;
use tauri_plugin_shell::ShellExt;

/// File types that may be opened; mirrors the allowlist of md-api (`internal/docsource`).
/// Executables, scripts and app bundles are deliberately absent.
const OPENABLE_EXTENSIONS: &[&str] = &[
    "pdf", "epub", "mobi", "azw", "azw3", "djvu", "doc", "docx", "odt", "rtf", "ppt", "pptx", "odp",
    "html", "htm", "txt",
];

/// Checks that `target` is an http(s) URL or an existing, absolute, allowlisted regular file.
pub fn validate(target: &str) -> Result<(), String> {
    if target.starts_with("https://") || target.starts_with("http://") {
        return Ok(());
    }
    let path = Path::new(target);
    if !path.is_absolute() {
        return Err("Pfad der Originalquelle ist nicht absolut".to_string());
    }
    let allowed = path
        .extension()
        .and_then(|e| e.to_str())
        .map(|e| OPENABLE_EXTENSIONS.contains(&e.to_ascii_lowercase().as_str()))
        .unwrap_or(false);
    if !allowed {
        return Err("Dateityp der Originalquelle wird nicht geöffnet".to_string());
    }
    // symlink_metadata would reject links; metadata follows them so that linked library files work,
    // and the allowlist above still applies to the link's own name.
    match std::fs::metadata(path) {
        Ok(meta) if meta.is_file() => Ok(()),
        _ => Err("Originalquelle nicht gefunden".to_string()),
    }
}

/// Opens a validated source with the OS default application.
pub fn open(app: &AppHandle, target: &str) -> Result<(), String> {
    validate(target)?;
    #[allow(deprecated)]
    app.shell()
        .open(target, None)
        .map_err(|e| format!("Originalquelle konnte nicht geöffnet werden: {e}"))
}

#[cfg(test)]
mod tests {
    use super::validate;
    use std::fs;

    #[test]
    fn accepts_urls_and_allowlisted_files() {
        let dir = std::env::temp_dir().join(format!("md-src-test-{}", std::process::id()));
        fs::create_dir_all(&dir).unwrap();
        let pdf = dir.join("Book.PDF");
        let script = dir.join("run.sh");
        fs::write(&pdf, b"%PDF").unwrap();
        fs::write(&script, b"echo").unwrap();

        assert!(validate("https://example.org/a.pdf").is_ok());
        assert!(validate("http://example.org").is_ok());
        assert!(validate(pdf.to_str().unwrap()).is_ok());
        assert!(validate(script.to_str().unwrap()).is_err());
        assert!(validate(dir.join("missing.pdf").to_str().unwrap()).is_err());
        assert!(validate("relative/Book.pdf").is_err());
        assert!(validate("file:///etc/passwd").is_err());
        assert!(validate(dir.to_str().unwrap()).is_err());

        fs::remove_dir_all(&dir).unwrap();
    }
}
