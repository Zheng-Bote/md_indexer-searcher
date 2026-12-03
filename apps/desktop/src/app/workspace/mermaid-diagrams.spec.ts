// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { marked } from 'marked';
import { MermaidDiagrams } from './mermaid-diagrams';
import { MermaidRenderer, svgImage } from './mermaid-renderer.service';

@Component({
  imports: [MermaidDiagrams],
  template: `<div [innerHTML]="html()" [appMermaidDiagrams]="html()"></div>`,
})
class Host {
  readonly html = signal('');
}

const markdown = (code: string) =>
  marked.parse(`Text\n\n\`\`\`mermaid\n${code}\n\`\`\`\n\n\`\`\`go\nx\n\`\`\``, { async: false });

describe('MermaidDiagrams', () => {
  const render = vi.fn();

  async function show(...codes: string[]): Promise<HTMLElement> {
    TestBed.configureTestingModule({
      providers: [{ provide: MermaidRenderer, useValue: { render } }],
    });
    const fixture = TestBed.createComponent(Host);
    for (const code of codes) {
      fixture.componentInstance.html.set(markdown(code));
      await fixture.whenStable();
      await new Promise((r) => setTimeout(r));
    }
    return fixture.nativeElement as HTMLElement;
  }

  beforeEach(() => {
    render.mockReset();
    render.mockImplementation(async (code: string, theme: string) => ({
      src: `data:,${theme}-${code.trim()}`,
      width: 4,
      height: 2,
    }));
  });

  it('shows Mermaid blocks as diagrams and keeps their code', async () => {
    const el = await show('a-->b');

    expect(Array.from(el.querySelectorAll('img'), (i) => i.getAttribute('src'))).toEqual([
      'data:,default-a-->b',
      'data:,dark-a-->b',
    ]);
    expect(el.querySelector('details pre')?.textContent).toContain('a-->b');
    expect(el.querySelectorAll('pre').length).toBe(2);
  });

  it('draws new content again', async () => {
    const el = await show('a-->b', 'c-->d');

    expect(el.querySelectorAll('figure').length).toBe(1);
    expect(el.querySelector('img')?.getAttribute('src')).toBe('data:,default-c-->d');
  });

  it('keeps invalid code visible with a notice', async () => {
    render.mockRejectedValue(new Error('Parse error on line 2:\nfoo'));
    const el = await show('nope');

    expect(el.querySelector('img')).toBeNull();
    expect(el.querySelector('pre > code.language-mermaid')?.textContent).toContain('nope');
    expect(el.querySelector('.mermaid-error')?.textContent).toContain('Parse error on line 2');
  });

  it('converts SVG markup to a well-formed image with its natural size', () => {
    const { src, width, height } = svgImage(
      '<svg width="100%" viewBox="0 0 40 19.5"><text>a<br>&nbsp;b</text></svg>',
    );
    const xml = decodeURIComponent(src.slice(src.indexOf(',') + 1));
    const doc = new DOMParser().parseFromString(xml, 'image/svg+xml');

    expect(doc.querySelector('parsererror')).toBeNull();
    expect(doc.documentElement.getAttribute('width')).toBe('40');
    expect([width, height]).toEqual([40, 20]);
  });
});
