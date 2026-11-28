// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

//! Lightweight host hardware inspection (total RAM, CPU cores, OS, architecture)
//! for recommending suitable local and cloud LLM / embedding models.

use std::process::Command;

use serde::Serialize;

/// Host hardware summary exposed to the frontend.
#[derive(Clone, Serialize, PartialEq, Eq, Debug)]
#[serde(rename_all = "camelCase")]
pub struct SystemInfo {
    pub total_memory_gb: u64,
    pub cpu_cores: usize,
    pub arch: String,
    pub os: String,
}

/// Detects the host's total physical memory (rounded to GiB), CPU core count, OS, and architecture.
pub fn detect() -> SystemInfo {
    let cpu_cores = std::thread::available_parallelism()
        .map(|n| n.get())
        .unwrap_or(1);
    let total_memory_gb = detect_total_memory_bytes()
        .map(bytes_to_gib)
        .unwrap_or(0);
    SystemInfo {
        total_memory_gb,
        cpu_cores,
        arch: std::env::consts::ARCH.to_string(),
        os: std::env::consts::OS.to_string(),
    }
}

fn bytes_to_gib(bytes: u64) -> u64 {
    const GIB: u64 = 1024 * 1024 * 1024;
    if bytes == 0 {
        0
    } else {
        (bytes + GIB / 2) / GIB
    }
}

fn detect_total_memory_bytes() -> Option<u64> {
    if cfg!(target_os = "linux") {
        let content = std::fs::read_to_string("/proc/meminfo").ok()?;
        return parse_proc_meminfo(&content);
    }
    if cfg!(target_os = "macos") {
        let out = Command::new("sysctl")
            .args(["-n", "hw.memsize"])
            .output()
            .ok()?;
        if !out.status.success() {
            return None;
        }
        return String::from_utf8_lossy(&out.stdout).trim().parse().ok();
    }
    if cfg!(target_os = "windows") {
        let out = Command::new("powershell")
            .args([
                "-NoProfile",
                "-Command",
                "(Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory",
            ])
            .output()
            .ok()?;
        if !out.status.success() {
            return None;
        }
        return String::from_utf8_lossy(&out.stdout).trim().parse().ok();
    }
    None
}

fn parse_proc_meminfo(content: &str) -> Option<u64> {
    for line in content.lines() {
        if let Some(rest) = line.strip_prefix("MemTotal:") {
            let kb_str = rest.split_whitespace().next()?;
            let kb: u64 = kb_str.parse().ok()?;
            return Some(kb * 1024);
        }
    }
    None
}

#[cfg(test)]
mod tests {
    use super::{bytes_to_gib, detect, parse_proc_meminfo};

    #[test]
    fn parses_linux_proc_meminfo() {
        let sample = "MemTotal:       32768000 kB\nMemFree:         1024000 kB\n";
        assert_eq!(parse_proc_meminfo(sample), Some(32_768_000 * 1024));
        assert_eq!(bytes_to_gib(32_768_000 * 1024), 31);
    }

    #[test]
    fn rounds_bytes_to_gib() {
        assert_eq!(bytes_to_gib(0), 0);
        assert_eq!(bytes_to_gib(16 * 1024 * 1024 * 1024), 16);
        assert_eq!(bytes_to_gib(32 * 1024 * 1024 * 1024), 32);
    }

    #[test]
    fn detects_non_empty_host_info() {
        let info = detect();
        assert!(info.cpu_cores >= 1);
        assert!(!info.arch.is_empty());
        assert!(!info.os.is_empty());
    }
}
