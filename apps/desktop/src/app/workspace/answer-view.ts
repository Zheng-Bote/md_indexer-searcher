// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, computed, input, output } from '@angular/core';
import { HlmAlertImports } from '@spartan-ng/helm/alert';
import { HlmBadgeImports } from '@spartan-ng/helm/badge';
import { HlmCardImports } from '@spartan-ng/helm/card';
import { marked } from 'marked';
import { Answer, RetrievalScope, SourceCitation, Usage } from '../core/api.types';
import { MermaidDiagrams } from './mermaid-diagrams';
import { providerLabel } from './model-options';

@Component({
  selector: 'app-answer-view',
  imports: [HlmAlertImports, HlmCardImports, HlmBadgeImports, MermaidDiagrams],
  template: `
    <section hlmCard aria-labelledby="answer-title">
      <div hlmCardHeader>
        <h2 hlmCardTitle id="answer-title">Antwort</h2>
        <p hlmCardDescription class="flex flex-wrap items-center gap-x-1.5">
          <span hlmBadge [variant]="answer().locality === 'cloud' ? 'default' : 'outline'">{{
            origin()
          }}</span>
          {{ answer().model }} · {{ answer().intent }}
          @if (durationMs() !== null) {
            · Antwortzeit {{ duration() }} min
          }
        </p>
      </div>
      <div hlmCardContent class="flex flex-col gap-5">
        <!-- Rendered via [innerHTML], so Angular's sanitizer strips scripts and event handlers. -->
        <div class="answer-markdown" [innerHTML]="html()" [appMermaidDiagrams]="html()"></div>

        @if (sources().length > 0) {
          <div>
            <h3 class="mb-1.5 text-sm font-medium">Quellen</h3>
            <ul class="flex flex-col gap-1 text-sm">
              @for (source of sources(); track $index) {
                <li>
                  <button
                    type="button"
                    class="hover:bg-muted focus-visible:ring-ring rounded px-1 text-start focus-visible:ring-2 focus-visible:outline-none"
                    [title]="source.path"
                    (click)="sourceSelected.emit(source)"
                  >
                    <span class="font-mono underline-offset-2 hover:underline">{{
                      fileName(source.path)
                    }}</span>
                    @if (source.section) {
                      <span class="text-muted-foreground"> · {{ source.section }}</span>
                    }
                    @if (statusNote(source); as note) {
                      <span class="text-muted-foreground italic" data-testid="citation-status">
                        · {{ note }}</span
                      >
                    }
                    @if (source.source; as original) {
                      <span
                        class="text-muted-foreground"
                        [title]="original.raw"
                        data-testid="original-source"
                        >({{ original.name }}{{ original.exists ? '' : ', nicht gefunden' }})</span
                      >
                    }
                  </button>
                </li>
              }
            </ul>
          </div>
        }

        @if (unverified().length > 0) {
          <div hlmAlert data-testid="unverified-citations">
            <h3 hlmAlertTitle>
              {{ unverified().length }}
              {{ unverified().length === 1 ? 'Zitat' : 'Zitate' }} ohne Beleg im Kontext
            </h3>
            <div hlmAlertDescription>
              <p>
                Das Modell hat Dokumente zitiert, die ihm nicht vorlagen. Sie fehlen deshalb in den
                Quellen:
              </p>
              <ul class="mt-1 list-disc ps-5 font-mono text-xs">
                @for (cite of unverified(); track $index) {
                  <li>{{ cite.path }}{{ cite.section ? '#' + cite.section : '' }}</li>
                }
              </ul>
            </div>
          </div>
        }

        @if (usage(); as line) {
          <p class="text-muted-foreground text-xs" data-testid="usage">{{ line }}</p>
        }
        @if (scope(); as line) {
          <p class="text-muted-foreground text-xs" data-testid="answer-scope">{{ line }}</p>
        }

        @if (gaps().length > 0) {
          <div>
            <h3 class="mb-1.5 text-sm font-medium">Wissenslücken</h3>
            <ul class="flex flex-col gap-1.5 text-sm">
              @for (gap of gaps(); track $index) {
                <li class="flex flex-wrap items-center gap-2">
                  <span hlmBadge variant="outline">{{ gap.entity }}</span>
                  <span>{{ gap.reason }}</span>
                </li>
              }
            </ul>
          </div>
        }
      </div>
    </section>
  `,
})
export class AnswerView {
  readonly answer = input.required<Answer>();
  /** Wall-clock time from sending the question to receiving the answer. */
  readonly durationMs = input<number | null>(null);
  /** Emitted when the user opens a cited source. */
  readonly sourceSelected = output<SourceCitation>();

  protected readonly html = computed(() => marked.parse(this.answer().answer, { async: false }));
  protected readonly sources = computed(() => this.answer().sources ?? []);
  protected readonly gaps = computed(() => this.answer().gaps ?? []);
  protected readonly unverified = computed(() => this.answer().citation_check?.unverified ?? []);
  protected readonly usage = computed(() => formatUsage(this.answer().usage));
  protected readonly scope = computed(() => {
    const plan = this.answer().plan;
    const text = formatScopes(plan?.scope);
    if (!text) {
      return null;
    }
    const count = plan?.scope_documents;
    return count === undefined
      ? `Suchbereich: ${text}`
      : `Suchbereich: ${text} (${documentCount(count)})`;
  });
  protected readonly duration = computed(() => formatDuration(this.durationMs() ?? 0));
  protected readonly origin = computed(() => {
    const a = this.answer();
    return a.locality === 'cloud' ? `Cloud · ${providerLabel(a.provider, a.model)}` : 'Lokal';
  });

  protected statusNote(source: SourceCitation): string | null {
    switch (source.status) {
      case 'path_only':
        return 'Abschnitt nicht im Kontext';
      case 'context':
        return 'nicht zitiert';
      default:
        return null;
    }
  }

  protected fileName(path: string): string {
    return path.split(/[\\/]/).pop() ?? path;
  }
}

/**
 * Formats token counts, context budget use and the estimated cost as one line, e.g.
 * `3,1k → 420 Tokens · Kontext 78 % · ~0,0042 $`.
 */
export function formatUsage(usage: Usage | null | undefined): string | null {
  if (!usage) {
    return null;
  }
  const approx = usage.estimated ? '~' : '';
  const parts = [
    `${approx}${formatTokens(usage.prompt_tokens)} → ${approx}${formatTokens(usage.output_tokens)} Tokens`,
  ];
  if (usage.context_budget > 0) {
    const percent = Math.round((usage.context_tokens / usage.context_budget) * 100);
    let context = `Kontext ${percent} %`;
    if (usage.context_truncated) {
      context += ` (gekürzt, ${usage.dropped_blocks ?? 0} Treffer weggelassen)`;
    }
    parts.push(context);
  }
  const cost = usage.estimated_cost;
  if (cost) {
    const amount = new Intl.NumberFormat('de-DE', {
      style: 'currency',
      currency: cost.currency,
      minimumSignificantDigits: 2,
      maximumSignificantDigits: 2,
    }).format(cost.amount);
    parts.push(`~${amount}`);
  }
  return parts.join(' · ');
}

/** Formats a token count compactly: `420`, `3,1k`. */
export function formatTokens(n: number): string {
  if (n < 1000) {
    return String(n);
  }
  return `${(n / 1000).toFixed(1).replace('.', ',')}k`;
}

/** Formats milliseconds as `m:ss`. */
export function formatDuration(ms: number): string {
  const totalSeconds = Math.round(ms / 1000);
  const seconds = totalSeconds % 60;
  return `${Math.floor(totalSeconds / 60)}:${seconds.toString().padStart(2, '0')}`;
}

/** Renders scopes as e.g. `docs/adr/** #security und #reviewed`; null when nothing is restricted. */
export function formatScopes(
  scopes: (RetrievalScope | null | undefined)[] | null | undefined,
): string | null {
  const parts = (scopes ?? [])
    .map((s) => [...(s?.paths ?? []), ...(s?.tags ?? []).map((t) => `#${t}`)].join(' '))
    .filter((p) => p.length > 0);
  return parts.length > 0 ? parts.join(' und ') : null;
}

function documentCount(n: number): string {
  if (n === 0) {
    return 'keine Dokumente';
  }
  return n === 1 ? '1 Dokument' : `${n.toLocaleString('de-DE')} Dokumente`;
}
