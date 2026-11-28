// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

fn main() {
    // generate_context! embeds the icons and externalBin sidecars only when the crate is recompiled;
    // rerunning the build script on icon or sidecar changes forces Cargo to pick up updated binaries.
    println!("cargo:rerun-if-changed=icons");
    println!("cargo:rerun-if-changed=binaries");
    tauri_build::build()
}
