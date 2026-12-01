<!--
SPDX-FileCopyrightText: 2026 Zheng-Bote
SPDX-License-Identifier: Apache-2.0
-->

# md-indexer-desktop

Desktop client for md-indexer (Tauri v2, Angular 22, Spartan-ng). Pick a vault, choose the models, ask questions.

## How it works

- The app starts `md-api -allow-unindexed -ai` on `127.0.0.1` immediately on startup so models can be discovered, recommended (based on host RAM), and tested ("Modell testen") even before a vault is selected or indexed.
- Selecting a vault that has no index yet transitions to "Nicht indexiert"; clicking **"Vault indexieren"** (or **"Neu indexieren"**) runs `md-indexer -dir <vault>` with a live progress bar (`Notizen` / `Embeddings`) and then starts `md-api -ai -vault <vault>` serving `/api/ai/ask`, `/api/ai/ask/stream`, `/api/ai/models`, `/api/ai/models/test`, `/api/stats`, `/api/search`, `/api/backlinks/{name}` and `/api/document`.
- Once indexed, the sidebar shows vault statistics (`Notizen · Entitäten · Embeddings`), the top search bar provides instant FTS5 full-text search without calling an LLM, and `DocumentViewer` lists clickable incoming backlinks. Questions stream tokens live via SSE and can be aborted at any time via **"Abbrechen"**. If a model emits its reasoning as text (ignoring `think: false`), md-api sends a `reset` event and the preview is cleared, so only the answer remains.
- Changing the vault, the embedding model or the `.env` file restarts both sidecars. Unchanged notes are not re-parsed, and embeddings are only computed for sections that are missing them.
- The answer model is sent with every question (`POST /api/ai/ask` with `model`), so switching it needs no restart. "Antwort-Modell" lists local Ollama generation models (largest first, with parameter size) and, grouped per provider, the cloud models configured in md_indexer's `.env`; "Embedding-Modell" lists embedding models only.
- Cloud providers: the app only stores the **path** of the `.env` ("Cloud-Anbieter (.env)", default `~/.config/md-indexer/.env`) and passes it to `md-api` as `MD_AI_ENV_FILE`; `md-api` reads the keys itself, so they never pass through the app or `settings.json`. Before the first question to a cloud provider the app asks for consent (valid until it closes); answers show "Lokal" or "Cloud · <Provider>", and provider errors (invalid key, rate limit, refusal, truncated answer) get specific messages.
- Without an embedding model, `md-api` runs with `-vectors=false` (full-text and graph retrieval only).
- Context budget: for local answer models the app computes the budget from host hardware and model so that reading the prompt takes about 45 s (Apple Silicon vs. CPU, RAM, parameter size, active parameters of MoE models, the model's context window; see `docs/benchmarks/context-budget.md`) and sends it with each question. It is shown below the answer model. If `max_context_tokens` is set in `ai.yaml`, that fixed value is used instead ("fest aus ai.yaml"); cloud models use `cloud_max_context_tokens`.
- `md-api` reads `~/.config/md-indexer/ai.yaml` as usual (Ollama host, context budget, …). Values chosen in the app take precedence.
- Clicking a source opens the document viewer. It loads the original Markdown via `/api/document` (stored in the index, so the app never reads vault files), hides frontmatter, scrolls to the cited section and turns resolvable wikilinks into links. "Zurück" walks the link history back to the answer, "Schließen"/`Esc` returns directly. External links, images and `![[embeds]]` are shown as text. Documents with a `source` frontmatter attribute show "Originalquelle: <file>" above the content; clicking it opens the original PDF/EPUB/… or URL with the system's default application (Tauri command `open_source`, allowlisted document types only). Answer sources and search hits show the original file name in parentheses. Sources the model did not cite are marked "nicht zitiert", cited sections that were not in the context "Abschnitt nicht im Kontext", and citations of documents that were not in the context are listed in a warning below the sources. A line below the answer shows prompt → answer tokens and how full the context budget was (`Kontext 78 %`, marked "gekürzt" when retrieved matches were left out); cloud models with a configured `pricing` entry also show the estimated cost.
- The app displays its current version in the header (`vX.Y.Z`) and asynchronously checks `https://github.com/Zheng-Bote/md_indexer-searcher/releases/latest` once on startup via its web redirect (avoiding `api.github.com` rate limits). When a newer release is found, a clickable badge (`Neuere Version vX.Y.Z verfügbar`) opens the release page in the system default browser.
- The sidebar shows the selected vault's folder name and its full path (wrapped, never truncated).
- Prompt collection: if `~/.config/md-indexer/prompts.yaml` exists (see `docs/prompts.example.yaml`), the question panel offers a "Modus" dropdown (sent as `mode_id`, remembered per vault until the app closes) and question templates with one field per placeholder. md-api reads the file per request and the panel reloads it whenever a dropdown gets focus, so edits show up without a restart.
- Settings are stored in `settings.json` in the app data directory (vault, answer model as `{provider, name}`, embedding model, `.env` path; older `model` entries are migrated).

## Development

From the repository root:

```bash
make desktop-dev   # go build sidecars -> src-tauri/binaries, then `tauri dev`
make desktop       # release bundles
```

In `apps/desktop`:

```bash
npm test           # Vitest unit tests (ng test)
npm run build      # Angular production build
cd src-tauri && cargo test
```

`ng serve` alone has no Tauri APIs; use `npm run tauri dev` (or `make desktop-dev`).

## Layout

- `src/app/core/`: Tauri bridge (`BackendService`), md-api client (`ApiClient`), settings store
- `src/app/workspace/`: vault picker, model selector, question panel, answer view, document viewer (`document-viewer.ts`, rendering in `markdown-document.ts`)
- `libs/ui/`: generated Spartan-ng helm components
- `src-tauri/src/sidecar.rs`: sidecar lifecycle (`SidecarManager`)
