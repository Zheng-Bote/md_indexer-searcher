<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Architecture Plan: Hardware-Aware Model Recommendations for Markdown Q&A

**Issue:** [#49](https://github.com/Zheng-Bote/md_indexer-searcher/issues/49)  
**Spec:** [spec.md](./spec.md)

## 1. Technical Design

### A. Rust System Inspection (`apps/desktop/src-tauri/src/sysinfo.rs`, `lib.rs`)

1. **`SystemInfo` struct:**
   ```rust
   #[derive(Clone, Serialize, PartialEq, Eq, Debug)]
   #[serde(rename_all = "camelCase")]
   pub struct SystemInfo {
       pub total_memory_gb: u64,
       pub cpu_cores: usize,
       pub arch: String,
       pub os: String,
   }
   ```
2. **Memory Detection (Zero extra crate dependencies):**
   - **Linux:** Parse `MemTotal:` from `/proc/meminfo` (in kB).
   - **macOS:** Run `sysctl -n hw.memsize` (in bytes).
   - **Windows:** Run `powershell -NoProfile -Command "(Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory"` (or fallback).
   - Convert bytes to rounded GiB (`(bytes + 512 * 1024 * 1024) / (1024 * 1024 * 1024)`).
   - `cpu_cores`: `std::thread::available_parallelism().map(|n| n.get()).unwrap_or(1)`.

### B. Angular Recommendation Heuristics (`apps/desktop/src/app/workspace/model-options.ts`)

1. **`ModelRecommendation`:**
   ```ts
   export interface ModelRecommendation {
     memoryGb: number;
     localAnswer: { ref: ModelRef; label: string } | null;
     cloudAnswer: { ref: ModelRef; label: string } | null;
     embedding: { name: string; label: string } | null;
   }
   ```
2. **Local Answer Model Selection (Markdown / German+English Q&A):**
   - Determine the max comfortable parameter count from `totalMemoryGb`:
     - `< 12 GB`: max `8.5e9` (8B class)
     - `12–23 GB`: max `16e9` (14B class)
     - `24–47 GB`: max `35e9` (32B class)
     - `>= 48 GB`: max `75e9` (70B class)
   - Filter local generation models (`kind !== 'embedding' && locality !== 'cloud'`).
   - Prefer models whose parameter count fits within the RAM budget (or if none fit or have unknown parameter size, consider all local generation models).
   - Score candidates by:
     - Family/name affinity for Markdown/RAG (`qwen3` > `qwen2.5` > `gemma3` > `llama3` > `mistral` > others)
     - Largest parameter size within the RAM budget (closer to the budget ceiling gives stronger reasoning while still fitting in RAM).
3. **Cloud Answer Model Selection:**
   - Among configured cloud generation models (`locality === 'cloud' && kind !== 'embedding'`), prefer strong text/reasoning models (`claude-sonnet` / `claude-opus` > `gemini-2.5` > `qwen3` > first available cloud model).
4. **Embedding Model Selection:**
   - Among local embedding models (`embeddingModels(models)`):
     - On `>= 8 GB` RAM: prefer `bge-m3` (multilingual DE/EN, dense semantic retrieval for Markdown notes), then `mxbai-embed-large`, then `nomic-embed-text`, then first available.
     - On `< 8 GB` RAM: prefer `nomic-embed-text` (lightweight), then `bge-m3`, then first available.
5. **UI Presentation (`workspace/model-selector.ts`):**
   - Under "Antwort-Modell": shows `Empfohlen für dein System (32 GB RAM):` with clickable badge(s) for `Lokal: <model>` and/or `Cloud: <provider>/<model>` to apply with one click (or marked as active when already selected).
   - Under "Embedding-Modell": shows `Empfohlen: <embedding model>` as a clickable badge to apply with one click.
