// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import {
  afterNextRender,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  Injector,
  input,
  linkedSignal,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { HlmAlertImports } from '@spartan-ng/helm/alert';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmSpinnerImports } from '@spartan-ng/helm/spinner';
import { ApiClient } from '../core/api-client.service';
import { DocumentSource, DocumentView } from '../core/api.types';
import { BackendService } from '../core/backend.service';
import { DOC_LINK_PREFIX, renderDocument } from './markdown-document';
import { MermaidDiagrams } from './mermaid-diagrams';

/** A document to show, optionally scrolled to a section heading. */
export interface SourceRef {
  path: string;
  title?: string;
  section?: string;
}

@Component({
  selector: 'app-document-viewer',
  imports: [HlmAlertImports, HlmButtonImports, HlmSpinnerImports, MermaidDiagrams],
  host: { '(document:keydown.escape)': 'closed.emit()' },
  template: `
    <div class="bg-background/80 fixed inset-0 z-40 backdrop-blur-sm" aria-hidden="true"></div>
    <section
      role="dialog"
      aria-modal="true"
      aria-labelledby="document-title"
      class="bg-background fixed inset-4 z-50 mx-auto flex max-w-4xl flex-col rounded-lg border shadow-lg"
    >
      <header class="flex items-center gap-2 border-b px-4 py-3">
        <button hlmBtn variant="outline" size="sm" type="button" (click)="back()">Zurück</button>
        <h2
          #heading
          id="document-title"
          tabindex="-1"
          class="min-w-0 flex-1 truncate font-semibold"
          [title]="current().path"
        >
          {{ title() }}
        </h2>
        <button hlmBtn variant="ghost" size="sm" type="button" (click)="closed.emit()">
          Schließen
        </button>
      </header>
      @if (originalSource(); as original) {
        <p class="border-b px-4 py-2 text-sm" data-testid="original-source">
          <span class="text-muted-foreground">Originalquelle: </span>
          @if (original.openable) {
            <button
              type="button"
              class="focus-visible:ring-ring rounded font-mono underline underline-offset-2 focus-visible:ring-2 focus-visible:outline-none"
              [title]="original.path ?? original.url ?? original.raw"
              (click)="openOriginal(original)"
            >
              {{ original.name }}
            </button>
          } @else {
            <span class="text-muted-foreground font-mono" [title]="original.path ?? original.raw">{{
              original.name
            }}</span>
            <span class="text-muted-foreground">
              ({{ original.exists ? 'Dateityp wird nicht geöffnet' : 'nicht gefunden' }})</span
            >
          }
          @if (openError(); as message) {
            <span class="text-destructive ms-2" role="alert">{{ message }}</span>
          }
        </p>
      }
      <div #content class="min-h-0 flex-1 overflow-y-auto px-6 py-4">
        @if (loading()) {
          <p class="text-muted-foreground flex items-center gap-2 text-sm">
            <hlm-spinner aria-hidden="true" /> Dokument wird geladen…
          </p>
        } @else if (error(); as message) {
          <div hlmAlert variant="destructive" role="alert">
            <h3 hlmAlertTitle>Dokument konnte nicht geladen werden</h3>
            <p hlmAlertDescription>{{ message }}</p>
          </div>
        } @else {
          <!-- Rendered via [innerHTML], so Angular's sanitizer strips scripts and event handlers. -->
          <article
            class="answer-markdown"
            [innerHTML]="html()"
            [appMermaidDiagrams]="html()"
            (diagramsDrawn)="keepSectionInView()"
            (click)="onContentClick($event)"
          ></article>
          @if (backlinks().length > 0) {
            <footer class="mt-6 border-t pt-4" data-testid="document-backlinks">
              <h3 class="mb-2 text-xs font-semibold uppercase tracking-wide">
                Backlinks ({{ backlinks().length }})
              </h3>
              <div class="flex flex-wrap gap-1.5">
                @for (bl of backlinks(); track bl) {
                  <button
                    hlmBtn
                    variant="outline"
                    size="sm"
                    type="button"
                    (click)="openBacklink(bl)"
                  >
                    {{ bl }}
                  </button>
                }
              </div>
            </footer>
          }
        }
      </div>
    </section>
  `,
})
export class DocumentViewer {
  private readonly api = inject(ApiClient);
  private readonly backend = inject(BackendService);
  private readonly injector = inject(Injector);

  readonly source = input.required<SourceRef>();
  readonly closed = output<void>();

  /** Documents visited before the current one; "Zurück" walks this stack. */
  private readonly history = signal<SourceRef[]>([]);
  protected readonly current = linkedSignal(() => this.source());
  private readonly doc = signal<DocumentView | null>(null);
  protected readonly backlinks = signal<string[]>([]);
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly html = computed(() => {
    const doc = this.doc();
    return doc ? renderDocument(doc.markdown, doc.links) : '';
  });
  protected readonly originalSource = computed(() => this.doc()?.source ?? null);
  protected readonly openError = signal<string | null>(null);
  protected readonly title = computed(
    () => this.doc()?.title ?? this.current().path.split(/[\\/]/).pop() ?? this.current().path,
  );

  private readonly heading = viewChild.required<ElementRef<HTMLElement>>('heading');
  private readonly content = viewChild.required<ElementRef<HTMLElement>>('content');
  private requestId = 0;
  /** Scroll position set by `reveal`, to tell whether the user has scrolled since. */
  private revealedTop = 0;

  constructor() {
    afterNextRender(() => this.heading().nativeElement.focus());
    effect(() => {
      const ref = this.current();
      untracked(() => void this.load(ref));
    });
  }

  protected back(): void {
    const previous = this.history().at(-1);
    if (!previous) {
      this.closed.emit();
      return;
    }
    this.history.update((h) => h.slice(0, -1));
    this.current.set(previous);
  }

  protected onContentClick(event: MouseEvent): void {
    const href = (event.target as Element).closest('a')?.getAttribute('href');
    if (!href?.startsWith(DOC_LINK_PREFIX)) {
      return;
    }
    event.preventDefault();
    this.history.update((h) => [...h, this.current()]);
    this.current.set({ path: decodeURIComponent(href.slice(DOC_LINK_PREFIX.length)) });
  }

  protected async openOriginal(original: DocumentSource): Promise<void> {
    const target = original.path ?? original.url;
    if (!target) {
      return;
    }
    this.openError.set(null);
    try {
      await this.backend.openSource(target);
    } catch (err) {
      this.openError.set(err instanceof Error ? err.message : String(err));
    }
  }

  protected async openBacklink(title: string): Promise<void> {
    try {
      const target = await this.api.documentByTitle(title, this.current().path);
      this.history.update((h) => [...h, this.current()]);
      this.current.set({ path: target.path });
    } catch {
      // Ignore unresolvable backlink titles.
    }
  }

  private async load(ref: SourceRef): Promise<void> {
    const id = ++this.requestId;
    this.loading.set(true);
    this.error.set(null);
    this.doc.set(null);
    this.backlinks.set([]);
    this.openError.set(null);
    try {
      const doc = ref.path
        ? await this.api.documentByPath(ref.path)
        : await this.api.documentByTitle(ref.title ?? '');
      if (id !== this.requestId) {
        return;
      }
      this.doc.set(doc);
      if (doc.title && typeof this.api.backlinks === 'function') {
        void this.api
          .backlinks(doc.title)
          .then((links) => {
            if (id === this.requestId) {
              this.backlinks.set(links);
            }
          })
          .catch(() => {});
      }
    } catch (err) {
      if (id !== this.requestId) {
        return;
      }
      const message = err instanceof Error ? err.message : String(err);
      this.error.set(message === 'document not found' ? 'Dokument nicht gefunden.' : message);
    } finally {
      if (id === this.requestId) {
        this.loading.set(false);
      }
    }
    afterNextRender(() => this.reveal(ref.section), { injector: this.injector });
  }

  /** Diagrams above the cited section move it; scroll there again unless the user has scrolled. */
  protected keepSectionInView(): void {
    if (this.content().nativeElement.scrollTop === this.revealedTop) {
      this.reveal(this.current().section);
    }
  }

  /** Scrolls to the cited section, or to the top for documents opened via wikilink. */
  private reveal(section: string | undefined): void {
    const container = this.content().nativeElement;
    const target = section
      ? Array.from(container.querySelectorAll('h1, h2, h3, h4, h5, h6')).find(
          (h) => h.textContent?.trim() === section.trim(),
        )
      : undefined;
    if (target) {
      target.scrollIntoView?.({ block: 'start' });
    } else {
      container.scrollTop = 0;
    }
    this.revealedTop = container.scrollTop;
  }
}
