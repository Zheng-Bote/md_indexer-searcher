// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

//! Writes an exported AI answer (Markdown) to a path the user picked in the save dialog. Only
//! Markdown files are written; a target inside the open vault needs explicit confirmation, because
//! md-indexer would index the export as a vault document, and never replaces an existing note.

use std::path::{Path, PathBuf};

/// Error returned when the target lies inside the vault and the user has not confirmed it yet.
pub const INSIDE_VAULT: &str = "inside_vault";

/// Resolves symlinks of the deepest existing ancestor, so `/var` and `/private/var` compare equal.
fn canonical(path: &Path) -> PathBuf {
    let mut existing = path.to_path_buf();
    let mut rest = Vec::new();
    while !existing.exists() {
        match (existing.parent(), existing.file_name()) {
            (Some(parent), Some(name)) => {
                rest.push(name.to_os_string());
                existing = parent.to_path_buf();
            }
            _ => return path.to_path_buf(),
        }
    }
    let mut out = existing.canonicalize().unwrap_or(existing);
    for name in rest.into_iter().rev() {
        out.push(name);
    }
    out
}

/// Reports whether `path` lies inside `vault` (compared component-wise, case-insensitive on macOS
/// and Windows file systems).
pub fn inside_vault(path: &Path, vault: &Path) -> bool {
    let p = canonical(path);
    let v = canonical(vault);
    if cfg!(any(target_os = "macos", target_os = "windows")) {
        let lower = |x: &Path| x.to_string_lossy().to_lowercase();
        Path::new(&lower(&p)).starts_with(Path::new(&lower(&v)))
    } else {
        p.starts_with(&v)
    }
}

/// Validates the target and writes `content`.
pub fn save(
    path: &str,
    content: &str,
    vault: Option<&str>,
    allow_in_vault: bool,
) -> Result<(), String> {
    let target = Path::new(path);
    if !target.is_absolute() {
        return Err("Zielpfad ist nicht absolut".to_string());
    }
    let markdown = target
        .extension()
        .and_then(|e| e.to_str())
        .map(|e| matches!(e.to_ascii_lowercase().as_str(), "md" | "markdown"))
        .unwrap_or(false);
    if !markdown {
        return Err("Exportiert wird nur in Markdown-Dateien (.md)".to_string());
    }
    if let Some(v) = vault.filter(|v| !v.is_empty()) {
        if inside_vault(target, Path::new(v)) {
            if target.exists() {
                return Err("Vorhandene Dateien im Vault werden nicht überschrieben".to_string());
            }
            if !allow_in_vault {
                return Err(INSIDE_VAULT.to_string());
            }
        }
    }
    std::fs::write(target, content)
        .map_err(|e| format!("Export konnte nicht geschrieben werden: {e}"))
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;

    fn temp_dir(name: &str) -> PathBuf {
        let dir = std::env::temp_dir().join(format!("md-export-{}-{name}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn writes_markdown_outside_the_vault() {
        let vault = temp_dir("vault");
        let out = temp_dir("out").join("antwort.md");
        save(out.to_str().unwrap(), "# Antwort\n", vault.to_str(), false).unwrap();
        assert_eq!(fs::read_to_string(&out).unwrap(), "# Antwort\n");
    }

    #[test]
    fn requires_confirmation_inside_the_vault() {
        let vault = temp_dir("vault2");
        let inside = vault.join("sub").join("a.md");
        fs::create_dir_all(inside.parent().unwrap()).unwrap();
        assert_eq!(
            save(inside.to_str().unwrap(), "x", vault.to_str(), false).unwrap_err(),
            INSIDE_VAULT
        );
        save(inside.to_str().unwrap(), "x", vault.to_str(), true).unwrap();
        assert!(inside.exists());
        // Existing notes are never overwritten, not even after confirmation.
        assert!(save(inside.to_str().unwrap(), "y", vault.to_str(), true).is_err());
        assert_eq!(fs::read_to_string(&inside).unwrap(), "x");
    }

    #[test]
    fn sibling_with_vault_name_prefix_is_outside() {
        let vault = temp_dir("v3");
        let sibling = temp_dir("v3-sibling");
        assert!(!inside_vault(&sibling.join("a.md"), &vault));
    }

    #[test]
    fn rejects_other_file_types_and_relative_paths() {
        let out = temp_dir("types");
        assert!(save(out.join("a.sh").to_str().unwrap(), "x", None, false).is_err());
        assert!(save("relative.md", "x", None, false).is_err());
        assert!(!out.join("a.sh").exists());
    }
}
