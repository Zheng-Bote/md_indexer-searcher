#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Zheng-Bote
# SPDX-License-Identifier: Apache-2.0
"""Context budget benchmark for local Ollama models (issue #84).

Purpose
  Measures how long a local model needs to read ("prefill") a prompt of a given context budget
  (`max_context_tokens` in ai.yaml) and how fast it then generates. The results back the
  hardware/model heuristic that picks the context budget automatically.

How it works
  - Builds prompts like md-ai: Markdown filler text sized at ~3 bytes per token, followed by a
    question; `num_ctx` is rounded up to steps of 8192 tokens, like md-ai's contextWindow().
  - Each prompt starts with a random nonce so Ollama cannot reuse a cached prompt prefix.
  - Only `--predict` tokens are generated (default 128), so the runtime is dominated by prefill.
  - Calls Ollama's /api/generate (no streaming) and prints the timings Ollama reports as a
    Markdown table. Budgets above a model's maximum context length are skipped.
  - Standard library only (Python 3.8+); reads the filler text, writes nothing.

Usage
  python3 docs/benchmarks/bench_context.py --text-dir docs | tee bench-<host>.md
  python3 docs/benchmarks/bench_context.py --text-dir docs --models qwen3:14b \
      --budgets 4000,8000,12000,16000,24000,32000

Options
  --text-dir   directory with .md files used as filler (e.g. `docs`; any notes work, they stay local)
  --models     comma-separated model names (default: all local generation models)
  --budgets    context budgets in tokens (default 4000,8000,12000,16000)
  --max-tokens answer budget used to size num_ctx, as md-ai's max_tokens (default 2048)
  --predict    tokens generated per run (default 128)
  --host       Ollama URL (default http://localhost:11434); --timeout seconds per request (default 1200)

Reading the table
  "Prefill s" is the wait before the first answer token: keep it below ~30-60 s for a usable app.
  "Load s" is only large on the first run of a model (loading it into memory).
"""

import argparse
import json
import pathlib
import platform
import subprocess
import sys
import urllib.request
import uuid

BYTES_PER_TOKEN = 3  # same estimate as md-ai's context builder
WINDOW_STEP = 8192  # same rounding as md-ai's contextWindow()


def call(host, path, payload, timeout):
    req = urllib.request.Request(
        host + path, data=json.dumps(payload).encode(), headers={"Content-Type": "application/json"}
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.load(resp)


def get(host, path):
    with urllib.request.urlopen(host + path, timeout=10) as resp:
        return json.load(resp)


def generation_models(host):
    out = []
    for m in get(host, "/api/tags")["models"]:
        info = call(host, "/api/show", {"model": m["name"]}, 30)
        if "completion" not in info.get("capabilities", ["completion"]):
            continue
        ctx_len = next((v for k, v in info.get("model_info", {}).items() if k.endswith(".context_length")), None)
        out.append((m["name"], m.get("details", {}).get("parameter_size", "?"), ctx_len))
    return out


def corpus(text_dir, needed_bytes):
    files = sorted(pathlib.Path(text_dir).rglob("*.md"))
    text = "\n\n".join(f.read_text(errors="ignore") for f in files)
    if not text:
        sys.exit(f"no .md files in {text_dir}")
    while len(text.encode()) < needed_bytes:  # repeat small corpora
        text += "\n\n" + text
    return text.encode()[:needed_bytes].decode(errors="ignore")


def host_info():
    info = f"{platform.system()} {platform.machine()}"
    if platform.system() == "Darwin":
        try:
            cpu = subprocess.run(["sysctl", "-n", "machdep.cpu.brand_string"], capture_output=True, text=True).stdout.strip()
            mem = int(subprocess.run(["sysctl", "-n", "hw.memsize"], capture_output=True, text=True).stdout) // 2**30
            info += f", {cpu}, {mem} GB"
        except (OSError, ValueError):
            pass
    return info


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--host", default="http://localhost:11434")
    ap.add_argument("--text-dir", required=True, help="directory with .md files used as context filler")
    ap.add_argument("--models", help="comma-separated model names (default: all local generation models)")
    ap.add_argument("--budgets", default="4000,8000,12000,16000", help="context budgets in tokens")
    ap.add_argument("--max-tokens", type=int, default=2048, help="answer budget used for num_ctx, as max_tokens")
    ap.add_argument("--predict", type=int, default=128, help="tokens to generate per run (keeps runs short)")
    ap.add_argument("--timeout", type=int, default=1200, help="seconds per request")
    args = ap.parse_args()

    budgets = [int(b) for b in args.budgets.split(",")]
    models = generation_models(args.host)
    if args.models:
        wanted = set(args.models.split(","))
        models = [m for m in models if m[0] in wanted]
    if not models:
        sys.exit("no matching local generation models")
    text = corpus(args.text_dir, max(budgets) * BYTES_PER_TOKEN)

    print(f"# Host: {host_info()}")
    print(f"# predict={args.predict}, max_tokens={args.max_tokens}, text={args.text_dir}\n")
    print("| Model | Params | Budget | num_ctx | Prompt tok | Load s | Prefill s | Prefill tok/s | Gen tok/s | Total s |")
    print("|---|---|---|---|---|---|---|---|---|---|")
    for name, params, ctx_len in models:
        for budget in budgets:
            context = text.encode()[: budget * BYTES_PER_TOKEN].decode(errors="ignore")
            prompt = (
                f"[run {uuid.uuid4()}]\n[Knowledge Context]\n{context}\n\n"
                "[User Question]\nSummarize the key architecture decisions in three sentences.\n"
            )
            num_ctx = ((len(prompt.encode()) // BYTES_PER_TOKEN + args.max_tokens) // WINDOW_STEP + 1) * WINDOW_STEP
            if ctx_len and num_ctx > ctx_len:
                print(f"| {name} | {params} | {budget} | {num_ctx} | – | – | – | – | – | skipped: model max {ctx_len} |")
                continue
            try:
                r = call(
                    args.host,
                    "/api/generate",
                    {
                        "model": name,
                        "prompt": prompt,
                        "stream": False,
                        "think": False,
                        "options": {"num_ctx": num_ctx, "num_predict": args.predict, "temperature": 0.2},
                    },
                    args.timeout,
                )
            except Exception as e:  # report and continue with the next run
                print(f"| {name} | {params} | {budget} | {num_ctx} | – | – | – | – | – | error: {e} |")
                continue
            s = lambda key: r.get(key, 0) / 1e9  # noqa: E731 - durations are in nanoseconds
            pe, ev = r.get("prompt_eval_count", 0), r.get("eval_count", 0)
            prefill, gen = s("prompt_eval_duration"), s("eval_duration")
            print(
                f"| {name} | {params} | {budget} | {num_ctx} | {pe} | {s('load_duration'):.1f} | {prefill:.1f} | "
                f"{pe / prefill if prefill else 0:.0f} | {ev / gen if gen else 0:.1f} | {s('total_duration'):.1f} |",
                flush=True,
            )


if __name__ == "__main__":
    main()
