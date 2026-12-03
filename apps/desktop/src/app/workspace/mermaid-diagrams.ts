// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import {
  afterRenderEffect,
  DestroyRef,
  Directive,
  ElementRef,
  inject,
  input,
  output,
} from '@angular/core';
import { toast } from '@spartan-ng/brain/sonner';
import { Diagram, MermaidRenderer } from './mermaid-renderer.service';

/**
 * Replaces the Mermaid code blocks of an element filled via `[innerHTML]` with diagrams. Bind the
 * same HTML, so new content is processed again. Diagrams are images: code written by a model can
 * neither run scripts nor add links to the page.
 */
@Directive({ selector: '[appMermaidDiagrams]' })
export class MermaidDiagrams {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly renderer = inject(MermaidRenderer);

  readonly html = input.required<string>({ alias: 'appMermaidDiagrams' });
  /** Emitted when all diagrams of the content are in place and its layout has changed. */
  readonly diagramsDrawn = output<void>();

  constructor() {
    const destroyRef = inject(DestroyRef);
    afterRenderEffect(() => {
      this.html();
      const codes = Array.from(this.host.querySelectorAll('pre > code.language-mermaid'));
      if (codes.length === 0) {
        return;
      }
      void Promise.all(
        codes.map((code) => this.replace(code.parentElement!, code.textContent ?? '')),
      ).then(() => {
        if (!destroyRef.destroyed) {
          this.diagramsDrawn.emit();
        }
      });
    });
  }

  private async replace(pre: HTMLElement, code: string): Promise<void> {
    try {
      const light = await this.renderer.render(code, 'default');
      const dark = await this.renderer.render(code, 'dark');
      const figure = element('figure', 'mermaid-diagram');
      pre.replaceWith(figure);
      figure.append(
        image(light, 'mermaid-light'),
        image(dark, 'mermaid-dark'),
        codeDetails(pre, code),
      );
    } catch (err) {
      const reason = (err instanceof Error ? err.message : String(err))
        .split('\n')[0]
        .replace(/:\s*$/, '');
      const note = element('p', 'mermaid-error');
      note.textContent = `Das Diagramm ist fehlerhaft und wird als Code gezeigt (${reason}).`;
      pre.before(note);
    }
  }
}

function codeDetails(pre: HTMLElement, code: string): HTMLElement {
  const details = element('details');
  const summary = element('summary');
  summary.textContent = 'Code anzeigen';
  const copy = element('button');
  copy.setAttribute('type', 'button');
  copy.textContent = 'Code kopieren';
  copy.addEventListener('click', () => {
    navigator.clipboard.writeText(code).then(
      () => toast.success('Diagramm-Code kopiert'),
      (err: unknown) => toast.error('Kopieren fehlgeschlagen', { description: String(err) }),
    );
  });
  details.append(summary, pre, copy);
  return details;
}

function image(diagram: Diagram, className: string): HTMLElement {
  const img = element('img', className);
  img.setAttribute('src', diagram.src);
  img.setAttribute('width', String(diagram.width));
  img.setAttribute('height', String(diagram.height));
  img.setAttribute('alt', 'Diagramm, Inhalt siehe Code');
  return img;
}

function element(tag: string, className = ''): HTMLElement {
  const el = document.createElement(tag);
  el.className = className;
  return el;
}
