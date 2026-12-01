// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

mod export;
mod sidecar;
mod source;
mod sysinfo;
mod version;

use sidecar::{BackendConfig, BackendStatus, SidecarManager};
use sysinfo::SystemInfo;
use tauri::{AppHandle, Manager, RunEvent, State};
use version::{VersionChecker, VersionStatus};

/// Starts or restarts `md-api` for the given vault (or in discovery mode without a vault) without
/// running `md-indexer` first. Readiness is reported through `backend-status` events.
#[tauri::command]
fn apply_config(
    app: AppHandle,
    manager: State<'_, SidecarManager>,
    vault: Option<String>,
    embedding_model: Option<String>,
    env_file: Option<String>,
) -> Result<(), String> {
    manager.apply(
        &app,
        BackendConfig {
            vault,
            embedding_model,
            env_file,
        },
        false,
    )
}

/// Runs `md-indexer` for the selected vault and then starts `md-api`.
#[tauri::command]
fn index_vault(
    app: AppHandle,
    manager: State<'_, SidecarManager>,
    vault: String,
    embedding_model: Option<String>,
    env_file: Option<String>,
) -> Result<(), String> {
    manager.apply(
        &app,
        BackendConfig {
            vault: Some(vault),
            embedding_model,
            env_file,
        },
        true,
    )
}

#[tauri::command]
fn backend_status(manager: State<'_, SidecarManager>) -> BackendStatus {
    manager.status()
}

/// Returns the running application version and checks GitHub `/releases/latest` once per run.
#[tauri::command]
async fn version_status(
    app: AppHandle,
    checker: State<'_, VersionChecker>,
) -> Result<VersionStatus, String> {
    let current = app.package_info().version.to_string();
    Ok(checker.check(current).await)
}

/// Opens an allowlisted GitHub release URL in the system default browser.
#[tauri::command]
fn open_release_url(app: AppHandle, url: String) -> Result<(), String> {
    version::open_release(&app, &url)
}

/// Opens a document's original source (allowlisted file type or http(s) URL) with the OS default app.
#[tauri::command]
fn open_source(app: AppHandle, target: String) -> Result<(), String> {
    source::open(&app, &target)
}

/// Writes an exported AI answer to a Markdown file picked in the save dialog. Returns the error
/// "inside_vault" when the target lies inside `vault` and `allow_in_vault` is false.
#[tauri::command]
fn save_markdown_export(
    path: String,
    content: String,
    vault: Option<String>,
    allow_in_vault: bool,
) -> Result<(), String> {
    export::save(&path, &content, vault.as_deref(), allow_in_vault)
}

/// Returns total RAM, CPU core count, OS, and architecture for model recommendations.
#[tauri::command]
fn system_info() -> SystemInfo {
    sysinfo::detect()
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_store::Builder::default().build())
        .plugin(tauri_plugin_http::init())
        .manage(SidecarManager::default())
        .manage(VersionChecker::default())
        .invoke_handler(tauri::generate_handler![
            apply_config,
            index_vault,
            backend_status,
            version_status,
            open_release_url,
            open_source,
            save_markdown_export,
            system_info
        ])
        .build(tauri::generate_context!())
        .expect("error while building tauri application")
        .run(|app, event| {
            if let RunEvent::Exit = event {
                app.state::<SidecarManager>().stop();
            }
        });
}
