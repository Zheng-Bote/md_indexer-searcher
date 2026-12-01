// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { ModelInfo, ModelRef, ModelsResponse, PROVIDER_NAMES } from '../core/api.types';
import { SystemInfo } from '../core/backend.service';
import { AppSettings } from '../core/settings.service';

export interface ModelOption {
  key: string;
  label: string;
  ref: ModelRef;
}

export interface ModelGroup {
  label: string;
  cloud: boolean;
  options: ModelOption[];
}

/** Select value of a model reference; provider IDs never contain "/". */
export function modelKey(ref: ModelRef): string {
  return `${ref.provider}/${ref.name}`;
}

export function parseModelKey(key: string): ModelRef {
  const slash = key.indexOf('/');
  return { provider: key.slice(0, slash), name: key.slice(slash + 1) };
}

/** Converts Ollama parameter sizes like "14.8B" or "566.70M" to a number for sorting; unknown sizes sort last. */
export function parameterCount(size: string | undefined): number {
  const match = /^([\d.]+)\s*([KMBT])?$/i.exec(size?.trim() ?? '');
  if (!match) {
    return -1;
  }
  const factor = { K: 1e3, M: 1e6, B: 1e9, T: 1e12 }[(match[2] ?? '').toUpperCase()] ?? 1;
  return parseFloat(match[1]) * factor;
}

/** Label of a local model: name, parameter size and whether it is loaded in memory. */
export function modelLabel(m: ModelInfo): string {
  return [m.name, m.parameter_size, m.loaded ? 'geladen' : undefined].filter(Boolean).join(' · ');
}

function providerOf(m: ModelInfo): string {
  return m.provider ?? 'ollama';
}

/**
 * Answer models: local generation models (largest first, with size label), then one group per cloud
 * provider. Embedding models are never offered; cloud models of the local daemon (":cloud") form
 * their own cloud group.
 */
export function answerModelGroups(models: ModelInfo[]): ModelGroup[] {
  const generation = models.filter((m) => m.kind !== 'embedding');
  const local = generation
    .filter((m) => m.locality !== 'cloud')
    .sort((a, b) => parameterCount(b.parameter_size) - parameterCount(a.parameter_size));
  const groups: ModelGroup[] = [];
  if (local.length > 0) {
    groups.push({
      label: 'Lokal',
      cloud: false,
      options: local.map((m) => {
        const ref = { provider: providerOf(m), name: m.name };
        return { key: modelKey(ref), label: modelLabel(m), ref };
      }),
    });
  }
  for (const m of generation.filter((m) => m.locality === 'cloud')) {
    const provider = providerOf(m);
    const label = `Cloud · ${m.provider_name && provider !== 'ollama' ? m.provider_name : providerLabel(provider, m.name)}`;
    let group = groups.find((g) => g.label === label);
    if (!group) {
      group = { label, cloud: true, options: [] };
      groups.push(group);
    }
    const ref = { provider, name: m.name };
    group.options.push({ key: modelKey(ref), label: m.name, ref });
  }
  return groups;
}

/** Embedding models only; models without a kind (older md-api) are kept. */
export function embeddingModels(models: ModelInfo[]): ModelInfo[] {
  return models.filter((m) => m.kind !== 'generation' && m.locality !== 'cloud');
}

/** Display name of a provider; the local daemon's ":cloud" models are served by Ollama's cloud. */
export function providerLabel(provider: string | undefined, model = ''): string {
  if (provider === 'ollama' && /:(.*-)?cloud$/.test(model)) {
    return 'Ollama Cloud';
  }
  return PROVIDER_NAMES[provider ?? ''] ?? provider ?? 'Ollama';
}

/** Compares Ollama model names; a name without tag means ":latest" (the tag follows the last "/"). */
export function sameModel(a: string, b: string): boolean {
  const withTag = (name: string) =>
    name.slice(name.lastIndexOf('/') + 1).includes(':') ? name : `${name}:latest`;
  return withTag(a) === withTag(b);
}

/** Result of checking the saved models against a freshly loaded model list. */
export interface SelectionCheck {
  /** Answer model to keep or persist (reset to md-api's default when the saved one is missing). */
  answerModel: ModelRef | null;
  answerNotice: string | null;
  /** True when neither the saved answer model nor md-api's default is available. */
  answerBlocked: boolean;
  embeddingNotice: string | null;
}

/**
 * Checks the saved models against the model list. A missing answer model is replaced by md-api's
 * default local model, never by a cloud model; a missing embedding model is only reported, since
 * changing it restarts the sidecars and re-embeds the vault. Models of the local daemon are not
 * checked while it is unreachable.
 */
export function checkSelection(settings: AppSettings, response: ModelsResponse): SelectionCheck {
  const localReachable = !response.local_error;
  const checkable = (ref: ModelRef) => localReachable || ref.provider !== 'ollama';
  const available = (ref: ModelRef) =>
    response.models.some(
      (m) => m.kind !== 'embedding' && providerOf(m) === ref.provider && sameModel(m.name, ref.name),
    );

  const result: SelectionCheck = {
    answerModel: settings.answerModel,
    answerNotice: null,
    answerBlocked: false,
    embeddingNotice: null,
  };
  const saved = settings.answerModel;
  const fallback: ModelRef | null = response.active.model
    ? { provider: 'ollama', name: response.active.model }
    : null;
  const savedUsable = saved && (!checkable(saved) || available(saved));
  if (!savedUsable && fallback) {
    if (checkable(fallback) && !available(fallback)) {
      result.answerBlocked = true;
      result.answerNotice = saved
        ? `${saved.name} und das Standardmodell ${fallback.name} sind nicht verfügbar – bitte ein verfügbares Modell wählen.`
        : `Das Standardmodell ${fallback.name} ist nicht installiert – bitte ein verfügbares Modell wählen.`;
    } else {
      result.answerModel = fallback;
      if (saved) {
        result.answerNotice = `${saved.name} ist nicht verfügbar – ${fallback.name} wird verwendet.`;
      }
    }
  }

  const embedding = settings.embeddingModel;
  if (
    embedding &&
    localReachable &&
    !embeddingModels(response.models).some((m) => sameModel(m.name, embedding))
  ) {
    result.embeddingNotice = `${embedding} ist nicht installiert – „ollama pull ${embedding}“ ausführen oder ein anderes Modell wählen.`;
  }
  return result;
}

/** Hardware-aware recommendation for local/cloud answer models and embedding models. */
export interface ModelRecommendation {
  memoryGb: number;
  localAnswer: { ref: ModelRef; label: string } | null;
  cloudAnswer: { ref: ModelRef; label: string } | null;
  embedding: { name: string; label: string } | null;
}

/** Maximum comfortable parameter count for a local LLM given total host RAM in GiB. */
function maxParametersForRam(memoryGb: number): number {
  if (memoryGb <= 0) {
    return 16e9;
  }
  if (memoryGb < 12) {
    return 9e9;
  }
  if (memoryGb < 24) {
    return 16e9;
  }
  if (memoryGb < 48) {
    return 35e9;
  }
  return 75e9;
}

/** Family affinity score for bilingual (DE/EN) Markdown and RAG question answering. */
function markdownFamilyScore(nameOrFamily: string): number {
  const s = nameOrFamily.toLowerCase();
  if (s.includes('qwen3')) return 50;
  if (s.includes('qwen2.5') || s.includes('qwen')) return 40;
  if (s.includes('gemma3') || s.includes('gemma')) return 35;
  if (s.includes('llama3') || s.includes('llama')) return 30;
  if (s.includes('mistral') || s.includes('deepseek')) return 25;
  return 10;
}

function cloudPreferenceScore(m: ModelInfo): number {
  const s = `${m.provider ?? ''} ${m.name}`.toLowerCase();
  if (s.includes('claude') && (s.includes('sonnet') || s.includes('opus'))) return 60;
  if (s.includes('claude')) return 50;
  if (s.includes('gemini') && s.includes('pro')) return 48;
  if (s.includes('gemini')) return 45;
  if (s.includes('qwen3') || s.includes('deepseek')) return 40;
  return 20;
}

/**
 * Recommends the best-fitting available local answer model, configured cloud answer model, and
 * local embedding model for Markdown/text Q&A based on the host's RAM and discovered models.
 */
export function recommendModels(
  models: ModelInfo[],
  systemInfo: SystemInfo | null,
): ModelRecommendation | null {
  if (models.length === 0) {
    return null;
  }
  const memoryGb = systemInfo?.totalMemoryGb ?? 0;
  const maxParams = maxParametersForRam(memoryGb);

  const localGen = models.filter((m) => m.kind !== 'embedding' && m.locality !== 'cloud');
  let localAnswer: { ref: ModelRef; label: string } | null = null;
  if (localGen.length > 0) {
    const fitting = localGen.filter((m) => {
      const p = parameterCount(m.parameter_size);
      return p <= 0 || p <= maxParams;
    });
    const pool = fitting.length > 0 ? fitting : localGen;
    const bestLocal = [...pool].sort((a, b) => {
      const scoreA = markdownFamilyScore(`${a.family ?? ''} ${a.name}`);
      const scoreB = markdownFamilyScore(`${b.family ?? ''} ${b.name}`);
      const paramA = parameterCount(a.parameter_size);
      const paramB = parameterCount(b.parameter_size);
      // When both fit in RAM, prefer larger models within the budget, then family affinity.
      if (fitting.length > 0 && paramA > 0 && paramB > 0 && Math.abs(paramA - paramB) >= 2e9) {
        return paramB - paramA;
      }
      if (scoreB !== scoreA) {
        return scoreB - scoreA;
      }
      return paramB - paramA;
    })[0];
    localAnswer = {
      ref: { provider: providerOf(bestLocal), name: bestLocal.name },
      label: bestLocal.parameter_size
        ? `${bestLocal.name} (${bestLocal.parameter_size})`
        : bestLocal.name,
    };
  }

  const cloudGen = models.filter((m) => m.kind !== 'embedding' && m.locality === 'cloud');
  let cloudAnswer: { ref: ModelRef; label: string } | null = null;
  if (cloudGen.length > 0) {
    const bestCloud = [...cloudGen].sort(
      (a, b) => cloudPreferenceScore(b) - cloudPreferenceScore(a),
    )[0];
    const provider = providerOf(bestCloud);
    const pLabel =
      bestCloud.provider_name && provider !== 'ollama'
        ? bestCloud.provider_name
        : providerLabel(provider, bestCloud.name);
    cloudAnswer = {
      ref: { provider, name: bestCloud.name },
      label: `${pLabel} · ${bestCloud.name}`,
    };
  }

  const embeds = embeddingModels(models);
  let embedding: { name: string; label: string } | null = null;
  if (embeds.length > 0) {
    const lowRam = memoryGb > 0 && memoryGb < 8;
    const rankEmbed = (m: ModelInfo): number => {
      const n = m.name.toLowerCase();
      if (lowRam) {
        if (n.includes('nomic-embed-text')) return 40;
        if (n.includes('all-minilm')) return 35;
        if (n.includes('bge-m3')) return 30;
        return 10;
      }
      if (n.includes('bge-m3')) return 50;
      if (n.includes('mxbai-embed-large') || n.includes('snowflake-arctic-embed')) return 40;
      if (n.includes('nomic-embed-text')) return 35;
      return 10;
    };
    const bestEmbed = [...embeds].sort((a, b) => rankEmbed(b) - rankEmbed(a))[0];
    embedding = { name: bestEmbed.name, label: bestEmbed.name };
  }

  if (!localAnswer && !cloudAnswer && !embedding) {
    return null;
  }
  return { memoryGb, localAnswer, cloudAnswer, embedding };
}

/** Wait before the first answer token that the automatic context budget aims for. */
const TARGET_PREFILL_SECONDS = 45;
/**
 * Prefill throughput (tokens/s) times effective billions of parameters, measured with
 * docs/benchmarks/context-budget.md: qwen3:14b prefills ~170 tok/s on an Apple M1 Max and ~42 tok/s
 * on a CPU-only machine.
 */
const PREFILL_RATE_APPLE_SILICON = 2500;
const PREFILL_RATE_CPU = 620;
/**
 * Mixture-of-experts models run only their active experts per token, plus shared layers; the factor
 * calibrates "total × used / count" to the measured speed of qwen3:30b-a3b (~460 tok/s on M1 Max).
 */
const MOE_ACTIVE_FACTOR = 3;
const MIN_AUTO_BUDGET = 2000;
/** Prefill slows down with longer prompts; above 16k tokens the 45 s target is no longer met. */
const MAX_AUTO_BUDGET = 16000;
/** Apple Silicon with less RAM keeps less room for the KV cache next to the model. */
const MAX_AUTO_BUDGET_SMALL_RAM = 12000;

/** Context budget for the selected answer model and where it comes from. */
export interface ContextBudget {
  tokens: number;
  /** auto: computed here; config: fixed in ai.yaml; cloud: cloud budget; default: md-api default. */
  source: 'auto' | 'config' | 'cloud' | 'default';
}

/**
 * Context budget for an answer model: cloud models keep md-api's cloud budget, an explicitly
 * configured local budget wins, otherwise the budget follows from the host and the model so that
 * reading the prompt takes about TARGET_PREFILL_SECONDS.
 */
export function contextBudget(
  model: ModelInfo | undefined,
  systemInfo: SystemInfo | null,
  active: ModelsResponse['active'] | null,
): ContextBudget | null {
  if (!active) {
    return null;
  }
  const capToModel = (tokens: number): number => {
    const reserve = (active.max_tokens ?? 2048) + 1000;
    return model?.context_length && model.context_length > reserve
      ? Math.min(tokens, model.context_length - reserve)
      : tokens;
  };
  if (model?.locality === 'cloud') {
    return { tokens: capToModel(active.cloud_max_context_tokens ?? 16000), source: 'cloud' };
  }
  const configured = active.max_context_tokens ?? 4000;
  if (active.max_context_tokens_configured) {
    return { tokens: configured, source: 'config' };
  }
  let billions = parameterCount(model?.parameter_size) / 1e9;
  if (model?.expert_count && model.expert_used_count) {
    billions *= (model.expert_used_count / model.expert_count) * MOE_ACTIVE_FACTOR;
  }
  if (!systemInfo || billions <= 0) {
    return { tokens: configured, source: 'default' };
  }
  const appleSilicon = systemInfo.os === 'macos' && systemInfo.arch === 'aarch64';
  const tokensPerSecond = (appleSilicon ? PREFILL_RATE_APPLE_SILICON : PREFILL_RATE_CPU) / billions;
  let tokens = Math.floor((tokensPerSecond * TARGET_PREFILL_SECONDS) / 1000) * 1000;
  const max =
    appleSilicon && systemInfo.totalMemoryGb < 24 ? MAX_AUTO_BUDGET_SMALL_RAM : MAX_AUTO_BUDGET;
  tokens = Math.min(Math.max(tokens, MIN_AUTO_BUDGET), max);
  return { tokens: capToModel(tokens), source: 'auto' };
}
