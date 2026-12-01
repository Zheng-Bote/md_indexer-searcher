// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import {
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { ApiClient } from '../core/api-client.service';
import { PromptPreset } from '../core/api.types';
import { formatScopes } from './answer-view';
import { WorkspaceService } from './workspace.service';

const SELECT_CLASS =
  'bg-background border-input focus-visible:ring-ring rounded-md border px-2 py-1 text-sm focus-visible:ring-2 focus-visible:outline-none';
const INPUT_CLASS =
  'bg-background border-input focus-visible:ring-ring min-w-0 flex-1 rounded-md border px-2 py-1 text-sm focus-visible:ring-2 focus-visible:outline-none aria-[invalid=true]:border-destructive';

/**
 * Answer mode and question templates from the prompt collection (GET /api/ai/prompts).
 * Hidden when the collection is empty or md-api cannot be reached.
 */
@Component({
  selector: 'app-prompt-bar',
  imports: [HlmButtonImports],
  template: `
    @if (modes().length > 0 || templates().length > 0) {
      <div class="flex flex-col gap-2" data-testid="prompt-bar">
        <div class="flex flex-wrap items-center gap-3">
          @if (modes().length > 0) {
            <label class="flex items-center gap-1.5 text-sm">
              <span class="font-medium">Modus</span>
              <select
                [class]="selectClass"
                data-testid="mode-select"
                [disabled]="disabled()"
                (change)="onMode($event)"
                (focus)="reload()"
              >
                <option value="" [selected]="!activeMode()">Standard</option>
                @for (m of modes(); track m.id) {
                  <option
                    [value]="m.id"
                    [selected]="m.id === activeMode()"
                    [title]="m.description ?? ''"
                  >
                    {{ m.label }}
                  </option>
                }
              </select>
            </label>
            @if (modeScope(); as text) {
              <span class="text-muted-foreground text-xs" data-testid="mode-scope"
                >Suchbereich des Modus: {{ text
                }}{{ filterActive() ? ' (gilt zusätzlich zum Filter)' : '' }}</span
              >
            }
          }
          @if (templates().length > 0) {
            <label class="flex items-center gap-1.5 text-sm">
              <span class="font-medium">Vorlage</span>
              <select
                [class]="selectClass"
                data-testid="template-select"
                [disabled]="disabled()"
                (change)="onTemplate($event)"
                (focus)="reload()"
              >
                <option value="" [selected]="!template()">Vorlage wählen…</option>
                @for (t of templates(); track t.id) {
                  <option [value]="t.id" [selected]="t.id === template()?.id">{{ t.label }}</option>
                }
              </select>
            </label>
          }
        </div>

        @if (template(); as t) {
          <form
            class="flex flex-col gap-2 rounded-md border p-2"
            data-testid="template-form"
            (submit)="apply($event, t)"
          >
            <p class="text-muted-foreground text-xs">{{ t.template }}</p>
            @for (v of t.vars ?? []; track v) {
              <label class="flex items-center gap-2 text-sm">
                <span class="w-20 shrink-0 font-mono">{{ v }}</span>
                <input
                  type="text"
                  [class]="inputClass"
                  [value]="values()[v] ?? ''"
                  [attr.aria-invalid]="touched() && !filled(v)"
                  [attr.data-var]="v"
                  (input)="onValue(v, $event)"
                />
              </label>
            }
            <div class="flex gap-2">
              <button hlmBtn size="sm" type="submit" [disabled]="!complete()">
                In Frage übernehmen
              </button>
              <button hlmBtn variant="ghost" size="sm" type="button" (click)="closeTemplate()">
                Schließen
              </button>
            </div>
          </form>
        }
      </div>
    }
  `,
})
export class PromptBar {
  private readonly api = inject(ApiClient);
  private readonly workspace = inject(WorkspaceService);

  readonly disabled = input(false);
  /** The completed template text; the user can still edit it before sending. */
  readonly templateApplied = output<string>();

  protected readonly selectClass = SELECT_CLASS;
  protected readonly inputClass = INPUT_CLASS;
  private readonly presets = signal<PromptPreset[]>([]);
  protected readonly modes = computed(() => this.presets().filter((p) => p.kind === 'mode'));
  protected readonly templates = computed(() =>
    this.presets().filter((p) => p.kind === 'template'),
  );
  /** The selected mode, if it still exists in the collection. */
  protected readonly activeMode = computed(() => {
    const id = this.workspace.selectedMode();
    return this.modes().some((m) => m.id === id) ? id : '';
  });
  /** The scope of the selected mode, shown so the restriction is visible before asking. */
  protected readonly modeScope = computed(() => {
    const mode = this.modes().find((m) => m.id === this.activeMode());
    return formatScopes([mode?.scope]);
  });
  /** A scope filter is set as well; both scopes apply. */
  protected readonly filterActive = computed(() => {
    const f = this.workspace.scopeFilter();
    return f.paths.length > 0 || f.tags.length > 0;
  });
  protected readonly template = signal<PromptPreset | null>(null);
  protected readonly values = signal<Record<string, string>>({});
  protected readonly touched = signal(false);
  protected readonly complete = computed(() =>
    (this.template()?.vars ?? []).every((v) => this.filled(v)),
  );

  constructor() {
    // Reload whenever md-api becomes ready (vault or model changes restart it).
    effect(() => {
      if (this.workspace.ready()) {
        untracked(() => void this.load());
      }
    });
  }

  protected filled(v: string): boolean {
    return (this.values()[v] ?? '').trim().length > 0;
  }

  protected onMode(event: Event): void {
    this.workspace.selectMode((event.target as HTMLSelectElement).value);
  }

  protected onTemplate(event: Event): void {
    const id = (event.target as HTMLSelectElement).value;
    this.template.set(this.templates().find((t) => t.id === id) ?? null);
    this.values.set({});
    this.touched.set(false);
  }

  protected onValue(v: string, event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.values.update((vals) => ({ ...vals, [v]: value }));
    this.touched.set(true);
  }

  protected apply(event: Event, t: PromptPreset): void {
    event.preventDefault();
    this.touched.set(true);
    if (!this.complete()) {
      return;
    }
    this.templateApplied.emit(fillTemplate(t.template ?? '', this.values()));
    this.closeTemplate();
  }

  protected closeTemplate(): void {
    this.template.set(null);
    this.values.set({});
    this.touched.set(false);
  }

  /** md-api re-reads the collection per request; reloading on focus shows edits without a restart. */
  protected reload(): void {
    void this.load();
  }

  private async load(): Promise<void> {
    try {
      this.presets.set((await this.api.listPrompts()).prompts ?? []);
    } catch {
      // No collection or no AI endpoint: the bar stays hidden.
      this.presets.set([]);
    }
  }
}

/** Replaces each {{name}} placeholder with its trimmed value. */
export function fillTemplate(template: string, values: Record<string, string>): string {
  return template.replace(/\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g, (match, name: string) =>
    values[name] !== undefined ? values[name].trim() : match,
  );
}
