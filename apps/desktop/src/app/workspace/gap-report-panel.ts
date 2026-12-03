// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, DOCUMENT, effect, inject, signal } from '@angular/core';
import { HlmAlertImports } from '@spartan-ng/helm/alert';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { ApiClient } from '../core/api-client.service';
import { GapReport } from '../core/api.types';
import { DocumentViewer, SourceRef } from './document-viewer';
import { WorkspaceService } from './workspace.service';

/** Knowledge gaps of the whole vault; affected documents open in the document viewer. */
@Component({
  selector: 'app-gap-report-panel',
  imports: [HlmAlertImports, HlmButtonImports, DocumentViewer],
  template: `
    <section
      class="flex flex-col gap-3 rounded-lg border p-3"
      aria-labelledby="gap-report-title"
      [attr.aria-busy]="loading()"
    >
      <div class="flex items-center gap-2">
        <h2 id="gap-report-title" class="text-sm font-medium">Wissenslücken im Vault</h2>
        <span class="text-muted-foreground min-w-0 flex-1 text-xs">
          @if (report(); as r) {
            {{ r.documents }} Dokumente geprüft
          } @else {
            Fehlende Dokumente, tote Links, offene ADRs (ohne KI)
          }
        </span>
        <button
          hlmBtn
          variant="outline"
          size="sm"
          type="button"
          [disabled]="!workspace.ready() || loading()"
          (click)="load()"
        >
          {{ loading() ? 'Prüfe…' : report() ? 'Neu prüfen' : 'Prüfen' }}
        </button>
        @if (report()) {
          <button hlmBtn variant="ghost" size="sm" type="button" (click)="report.set(null)">
            Schließen
          </button>
        }
      </div>

      @if (error(); as message) {
        <div hlmAlert variant="destructive" role="alert">
          <p hlmAlertDescription>{{ message }}</p>
        </div>
      }

      @if (report(); as r) {
        <div class="flex max-h-96 flex-col gap-2 overflow-y-auto text-sm">
          @for (category of r.categories; track category.id) {
            @if (category.total === 0) {
              <p class="text-muted-foreground">{{ category.label }}: keine</p>
            } @else {
              <details>
                <summary class="cursor-pointer font-medium">
                  {{ category.label }} ({{ category.total }})
                </summary>
                <ul class="mt-1 flex flex-col gap-1 ps-4">
                  @for (finding of category.findings; track $index) {
                    <li>
                      @if (finding.name) {
                        <strong>{{ finding.name }}</strong> in
                      }
                      @for (doc of finding.documents; track doc.path; let last = $last) {
                        <button
                          type="button"
                          class="focus-visible:ring-ring rounded text-start underline underline-offset-2 focus-visible:ring-2 focus-visible:outline-none"
                          [title]="doc.path"
                          (click)="open(doc)"
                        >
                          {{ doc.title }}</button
                        >{{ last ? '' : ', ' }}
                      }
                      @if (finding.document_count > finding.documents.length) {
                        und {{ finding.document_count - finding.documents.length }} weiteren
                      }
                      @if (finding.note) {
                        <span class="text-muted-foreground"> – {{ finding.note }}</span>
                      }
                    </li>
                  }
                  @if (category.total > category.findings.length) {
                    <li class="text-muted-foreground">
                      … und {{ category.total - category.findings.length }} weitere (vollständig mit
                      <code>md-ai gaps report --limit 0</code>)
                    </li>
                  }
                </ul>
              </details>
            }
          }
        </div>
      }
    </section>

    @if (openedSource(); as source) {
      <app-document-viewer [source]="source" (closed)="closeDocument()" />
    }
  `,
})
export class GapReportPanel {
  private readonly api = inject(ApiClient);
  protected readonly workspace = inject(WorkspaceService);
  private readonly document = inject(DOCUMENT);

  protected readonly report = signal<GapReport | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly openedSource = signal<SourceRef | null>(null);
  private opener: HTMLElement | null = null;

  constructor() {
    // A report belongs to one vault; drop it as soon as the backend restarts for another one.
    effect(() => {
      if (!this.workspace.ready()) {
        this.report.set(null);
        this.error.set(null);
      }
    });
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);
    try {
      this.report.set(await this.api.gapReport());
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.loading.set(false);
    }
  }

  protected open(doc: SourceRef): void {
    this.opener = this.document.activeElement as HTMLElement | null;
    this.openedSource.set(doc);
  }

  protected closeDocument(): void {
    this.openedSource.set(null);
    this.opener?.focus();
    this.opener = null;
  }
}
