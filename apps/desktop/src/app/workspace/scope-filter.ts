// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { HlmBadgeImports } from '@spartan-ng/helm/badge';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { ApiClient } from '../core/api-client.service';
import { ScopeFilter, WorkspaceService } from './workspace.service';

const INPUT_CLASS =
  'bg-background border-input focus-visible:ring-ring w-48 rounded-md border px-2 py-1 text-sm focus-visible:ring-2 focus-visible:outline-none';

type Kind = keyof ScopeFilter;

/**
 * Restricts questions to vault folders and/or tags (sent as `scope`). Folders and tags are suggested
 * from GET /api/folders and GET /api/tags; any text is accepted, so folder globs like `docs/**` work too.
 */
@Component({
  selector: 'app-scope-filter',
  imports: [HlmBadgeImports, HlmButtonImports],
  template: `
    @if (folders().length > 0 || tags().length > 0 || active()) {
      <fieldset class="flex flex-col gap-2" data-testid="scope-filter">
        <legend class="sr-only">Suchbereich</legend>
        <div class="flex flex-wrap items-center gap-3 text-sm">
          <label class="flex items-center gap-1.5">
            <span class="font-medium">Ordner</span>
            <input
              type="text"
              list="scope-folder-options"
              placeholder="z. B. Rust"
              autocomplete="off"
              [class]="inputClass"
              [disabled]="disabled()"
              data-testid="scope-folder"
              (change)="add('paths', $event)"
              (keydown.enter)="add('paths', $event)"
            />
          </label>
          <datalist id="scope-folder-options">
            @for (f of folders(); track f.path) {
              <option [value]="f.path">{{ documents(f.documents) }}</option>
            }
          </datalist>
          <label class="flex items-center gap-1.5">
            <span class="font-medium">Tag</span>
            <input
              type="text"
              list="scope-tag-options"
              placeholder="z. B. security"
              autocomplete="off"
              [class]="inputClass"
              [disabled]="disabled()"
              data-testid="scope-tag"
              (change)="add('tags', $event)"
              (keydown.enter)="add('tags', $event)"
            />
          </label>
          <datalist id="scope-tag-options">
            @for (t of tags(); track t.name) {
              <option [value]="t.name">{{ documents(t.documents) }}</option>
            }
          </datalist>
        </div>

        @if (active()) {
          <div class="flex flex-wrap items-center gap-1.5" data-testid="scope-chips">
            <span class="text-muted-foreground text-xs">Suchbereich:</span>
            <ul class="flex flex-wrap gap-1.5" aria-label="Aktiver Suchbereich">
              @for (p of filter().paths; track p) {
                <li hlmBadge variant="outline" class="gap-1">
                  <span>Ordner {{ p }}</span>
                  <button
                    type="button"
                    class="focus-visible:ring-ring rounded-sm px-0.5 focus-visible:ring-2 focus-visible:outline-none"
                    [attr.aria-label]="'Ordner ' + p + ' entfernen'"
                    [disabled]="disabled()"
                    (click)="remove('paths', p)"
                  >
                    ×
                  </button>
                </li>
              }
              @for (t of filter().tags; track t) {
                <li hlmBadge variant="outline" class="gap-1">
                  <span>#{{ t }}</span>
                  <button
                    type="button"
                    class="focus-visible:ring-ring rounded-sm px-0.5 focus-visible:ring-2 focus-visible:outline-none"
                    [attr.aria-label]="'Tag ' + t + ' entfernen'"
                    [disabled]="disabled()"
                    (click)="remove('tags', t)"
                  >
                    ×
                  </button>
                </li>
              }
            </ul>
            <button
              hlmBtn
              variant="ghost"
              size="sm"
              type="button"
              [disabled]="disabled()"
              (click)="clear()"
            >
              Alle entfernen
            </button>
          </div>
          <p class="text-muted-foreground text-xs">
            Gesucht wird nur in Dokumenten, die in einem der Ordner liegen{{
              filter().tags.length > 0 && filter().paths.length > 0 ? ' und' : ''
            }}{{ filter().tags.length > 0 ? ' einen der Tags tragen' : '' }}.
          </p>
        }
      </fieldset>
    }
  `,
})
export class ScopeFilterBar {
  private readonly api = inject(ApiClient);
  private readonly workspace = inject(WorkspaceService);

  readonly disabled = input(false);

  protected readonly inputClass = INPUT_CLASS;
  protected readonly folders = signal<{ path: string; documents: number }[]>([]);
  protected readonly tags = signal<{ name: string; documents: number }[]>([]);
  protected readonly filter = this.workspace.scopeFilter;
  protected readonly active = computed(
    () => this.filter().paths.length > 0 || this.filter().tags.length > 0,
  );

  constructor() {
    // Reload whenever md-api becomes ready (vault changes restart it).
    effect(() => {
      if (this.workspace.ready()) {
        untracked(() => void this.load());
      } else {
        this.folders.set([]);
        this.tags.set([]);
      }
    });
  }

  protected documents(n: number): string {
    return n === 1 ? '1 Dokument' : `${n.toLocaleString('de-DE')} Dokumente`;
  }

  /** Adds the typed or picked value; Enter must not submit the question form. */
  protected add(kind: Kind, event: Event): void {
    event.preventDefault();
    const input = event.target as HTMLInputElement;
    if (input.value.trim()) {
      this.workspace.addScope(kind, input.value);
      input.value = '';
    }
  }

  protected remove(kind: Kind, value: string): void {
    this.workspace.removeScope(kind, value);
  }

  protected clear(): void {
    this.workspace.clearScope();
  }

  private async load(): Promise<void> {
    const [folders, tags] = await Promise.allSettled([this.api.listFolders(), this.api.listTags()]);
    this.folders.set(folders.status === 'fulfilled' ? (folders.value.folders ?? []) : []);
    this.tags.set(tags.status === 'fulfilled' ? (tags.value.tags ?? []) : []);
  }
}
