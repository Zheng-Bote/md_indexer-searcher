<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# Context Budget Benchmarks

Measurements for the hardware- and model-aware context budget ([#84](https://github.com/Zheng-Bote/md_indexer-searcher/issues/84)), taken with [`bench_context.py`](bench_context.py):

```bash
python3 docs/benchmarks/bench_context.py --text-dir docs --models qwen3:14b --budgets 4000,8000,12000,16000,24000,32000
```

"Budget" is `max_context_tokens`; "Prefill" is the wait before the first answer token. Each run generates only 128 tokens; a full answer (up to `max_tokens`, default 2048) adds `answer tokens / Gen tok/s` on top.

## Apple M1 Max, 32 GB (macOS, 2026-12-01)

| Model | Params | Budget | num_ctx | Prompt tok | Load s | Prefill s | Prefill tok/s | Gen tok/s | Total s |
|---|---|---|---|---|---|---|---|---|---|
| qwen3:14b | 14.8B | 4000 | 8192 | 3794 | 4.6 | 22.2 | 171 | 20.4 | 31.9 |
| qwen3:14b | 14.8B | 8000 | 16384 | 7170 | 3.6 | 41.8 | 172 | 19.2 | 51.8 |
| qwen3:14b | 14.8B | 12000 | 16384 | 10167 | 0.0 | 62.7 | 162 | 18.3 | 69.8 |
| qwen3:14b | 14.8B | 16000 | 24576 | 13849 | 3.4 | 91.3 | 152 | 17.4 | 102.2 |
| qwen3:14b | 14.8B | 24000 | 32768 | 21063 | 3.4 | 156.4 | 135 | 15.8 | 164.8 |
| qwen3:14b | 14.8B | 32000 | 40960 | 26519 | 3.7 | 223.0 | 119 | 14.6 | 233.7 |

Findings:

- Prefill runs at a nearly constant ~150–170 tokens/s, so the wait grows linearly with the budget (~5.5 s per 1000 tokens).
- With a target of ≤ 30–60 s prefill, **8000** fits a 14B model on this machine; 12000 already waits ~1 min, 16000 ~1.5 min.
- A full 2048-token answer adds ~2 min at ~17–20 tokens/s, so `timeout_seconds` must cover prefill plus generation (≥ 300 s at 8000).
- md-ai's estimate of ~3 bytes per token is slightly conservative: a budget of 4000 produced ~3800 prompt tokens.

## Linux / CPU only

Pending.
