// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, computed, DOCUMENT, inject, signal } from '@angular/core';
import { HlmAlertImports } from '@spartan-ng/helm/alert';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { ApiClient } from '../core/api-client.service';
import { SearchResult } from '../core/api.types';
import { DocumentViewer, SourceRef } from './document-viewer';
import { WorkspaceService } from './workspace.service';

@Component({
  selector: 'app-search-panel',
  imports: [HlmAlertImports, HlmButtonImports, DocumentViewer],
  template: `
    <section class="flex flex-col gap-3 rounded-lg border p-3">
      <form class="flex items-center gap-2" (submit)="submit($event)">
        <label class="text-sm font-medium shrink-0" for="vault-search">Notiz-Schnellsuche</label>
        <input
          id="vault-search"
          type="search"
          class="bg-background border-input focus-visible:ring-ring min-w-0 flex-1 rounded-md border px-2.5 py-1.5 text-sm focus-visible:ring-2 focus-visible:outline-none"
          placeholder="Volltextsuche im Vault (ohne KI)…"
          [value]="query()"
          [disabled]="!workspace.ready() || loading()"
          (input)="onInput($event)"
        />
        <button hlmBtn variant="outline" size="sm" type="submit" [disabled]="!canSearch()">
          {{ loading() ? 'Suche…' : 'Suchen' }}
        </button>
        @if (searched() || results().length > 0) {
          <button hlmBtn variant="ghost" size="sm" type="button" (click)="clear()">
            Zurücksetzen
          </button>
        }
      </form>

      @if (error(); as msg) {
        <div hlmAlert variant="destructive" role="alert">
          <p hlmAlertDescription>{{ msg }}</p>
        </div>
      }

      @if (searched() && results().length === 0 && !error()) {
        <p class="text-muted-foreground text-xs" role="status">Keine passenden Notizen gefunden.</p>
      }

      @if (results().length > 0) {
        <ul class="flex max-h-60 flex-col gap-1.5 overflow-y-auto" data-testid="search-results">
          @for (hit of results(); track hit.document_id) {
            <li>
              <button
                type="button"
                class="hover:bg-muted focus-visible:ring-ring flex w-full flex-col gap-0.5 rounded-md border px-2.5 py-1.5 text-start focus-visible:ring-2 focus-visible:outline-none"
                [title]="hit.path"
                (click)="openDocument(hit)"
              >
                <span class="text-sm font-medium"
                  >{{ hit.title }}
                  @if (hit.source; as original) {
                    <span
                      class="text-muted-foreground font-normal"
                      [title]="original.raw"
                      data-testid="original-source"
                      >({{ original.name }}{{ original.exists ? '' : ', nicht gefunden' }})</span
                    >
                  }
                </span>
                <span class="text-muted-foreground truncate font-mono text-xs">{{ hit.path }}</span>
              </button>
            </li>
          }
        </ul>
      }
    </section>

    @if (openedSource(); as source) {
      <app-document-viewer [source]="source" (closed)="closeDocument()" />
    }
  `,
})
export class SearchPanel {
  private readonly api = inject(ApiClient);
  protected readonly workspace = inject(WorkspaceService);
  private readonly document = inject(DOCUMENT);

  protected readonly query = signal('');
  protected readonly loading = signal(false);
  protected readonly searched = signal(false);
  protected readonly results = signal<SearchResult[]>([]);
  protected readonly error = signal<string | null>(null);
  protected readonly openedSource = signal<SourceRef | null>(null);
  private opener: HTMLElement | null = null;

  protected readonly canSearch = computed(
    () => this.workspace.ready() && !this.loading() && this.query().trim().length > 0,
  );

  protected onInput(event: Event): void {
    this.query.set((event.target as HTMLInputElement).value);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.canSearch()) {
      return;
    }
    this.loading.set(true);
    this.error.set(null);
    try {
      const hits = await this.api.search(this.query().trim());
      this.results.set(hits);
      this.searched.set(true);
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.loading.set(false);
    }
  }

  protected clear(): void {
    this.query.set('');
    this.results.set([]);
    this.searched.set(false);
    this.error.set(null);
  }

  protected openDocument(hit: SearchResult): void {
    this.opener = this.document.activeElement as HTMLElement | null;
    this.openedSource.set({ path: hit.path, title: hit.title });
  }

  protected closeDocument(): void {
    this.openedSource.set(null);
    this.opener?.focus();
    this.opener = null;
  }
}
