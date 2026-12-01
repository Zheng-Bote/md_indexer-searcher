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

Model comparison at the same budgets (second run, same session):

| Model | Params | Budget | num_ctx | Prompt tok | Load s | Prefill s | Prefill tok/s | Gen tok/s | Total s |
|---|---|---|---|---|---|---|---|---|---|
| moophlo/Qwen3-Coder-30B-A3B-Instruct-GGUF:latest | 30.5B (MoE, ~3B active) | 8000 | 16384 | 7167 | 7.6 | 15.4 | 465 | 34.5 | 26.7 |
| moophlo/Qwen3-Coder-30B-A3B-Instruct-GGUF:latest | 30.5B (MoE, ~3B active) | 16000 | 24576 | 13838 | 5.9 | 41.9 | 330 | 29.4 | 52.3 |
| gemma4:12b | 12B | 8000 | 16384 | 7311 | 2.5 | 33.1 | 221 | 23.7 | 41.1 |
| gemma4:12b | 12B | 16000 | 24576 | 13831 | 0.0 | 63.3 | 219 | 21.9 | 69.2 |

| qwen3:30b-a3b-instruct-2507-q4_K_M | 30.5B (MoE, ~3.3B active) | 8000 | 16384 | 7161 | 2.8 | 15.4 | 464 | 45.7 | 21.1 |
| qwen3:30b-a3b-instruct-2507-q4_K_M | 30.5B (MoE, ~3.3B active) | 16000 | 24576 | 13841 | 7.6 | 40.1 | 345 | 37.1 | 51.2 |

Findings:

- The MoE model (~3B active parameters) prefills ~2.7× and generates ~1.8× faster than the dense `qwen3:14b`: 16000 tokens take as long as 8000 with `qwen3:14b`. Parameter size alone does not predict speed; active parameters do.
- `gemma4:12b` is ~25–30% faster than `qwen3:14b`.
- `qwen3:30b-a3b-instruct-2507` is as fast as the Coder model at prefill and the fastest generator (~46 tokens/s). The plain `qwen3:30b-a3b` tag is the thinking variant: it reasons even with `think: false` and is unsuitable for grounded answers.

## Answer quality: 8 vault questions, budget 8000 (Apple M1 Max, 32 GB, 2026-12-01)

Eight questions about a private 85-note vault (facts, an English note asked in German, architecture, a long list, a multi-note comparison, and one question that the vault cannot answer), run with `md-ai ask --json` after the fixes from #86 and #87.

| Model | Time for 8 answers | Citations verified / path only / unverified | Language | Notes |
|---|---|---|---|---|
| `qwen3:30b-a3b-instruct-2507-q4_K_M` | 123 s | 12 / 1 / 0 | always German | most complete, well-structured answers |
| `moophlo/Qwen3-Coder-30B-A3B-Instruct-GGUF` | 110 s | 12 / 0 / 2 | German, 1× English | the 2 "unverified" were numbered citations (fixed in #91) |
| `gemma4:12b` | 183 s | 10 / 11 / 0 | always German | good content, sometimes very short |
| `qwen3:14b` | 226 s | 10 / 1 / 0 | always German | correct but terse, slowest |

All models answered the unanswerable question with "no information". Questions that failed for every model failed because of retrieval (missing document, incomplete list, see #88), not because of the model. Longest answer: 1238 tokens, so `max_tokens: 2048` leaves enough headroom.

Recommendation for this machine: `qwen3:30b-a3b-instruct-2507-q4_K_M` (20 GB loaded, 100% GPU) with `max_context_tokens: 8000`.

- Prefill runs at a nearly constant ~150–170 tokens/s, so the wait grows linearly with the budget (~5.5 s per 1000 tokens).
- With a target of ≤ 30–60 s prefill, **8000** fits a 14B model on this machine; 12000 already waits ~1 min, 16000 ~1.5 min.
- A full 2048-token answer adds ~2 min at ~17–20 tokens/s, so `timeout_seconds` must cover prefill plus generation (≥ 300 s at 8000).
- md-ai's estimate of ~3 bytes per token is slightly conservative: a budget of 4000 produced ~3800 prompt tokens.

## Linux / CPU only

Pending.
