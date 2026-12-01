// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { TestBed } from '@angular/core/testing';
import { Answer } from '../core/api.types';
import { AnswerView, formatDuration } from './answer-view';

function render(answer: Answer, durationMs: number | null = null): HTMLElement {
  const fixture = TestBed.createComponent(AnswerView);
  fixture.componentRef.setInput('answer', answer);
  fixture.componentRef.setInput('durationMs', durationMs);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}

const base: Answer = {
  question: 'q',
  answer: '',
  intent: 'architecture',
  model: 'qwen3:14b',
  sources: null,
  gaps: null,
};

describe('AnswerView', () => {
  it('renders the Markdown answer, sources and gaps', () => {
    const el = render({
      ...base,
      answer: '## Pipeline\n\n- **Ingestion** liest MQTT',
      sources: [{ path: '/vault/arch/Ingestion Pipeline.md', section: 'Ablauf' }],
      gaps: [{ entity: 'MQTT Broker', reason: 'no ADR linked' }],
    });

    expect(el.querySelector('.answer-markdown h2')?.textContent).toBe('Pipeline');
    expect(el.querySelector('.answer-markdown strong')?.textContent).toBe('Ingestion');
    expect(el.textContent).toContain('Ingestion Pipeline.md');
    expect(el.textContent).toContain('Ablauf');
    expect(el.textContent).toContain('MQTT Broker');
  });

  it('shows the original source file of cited documents in parentheses', () => {
    const el = render({
      ...base,
      answer: 'ok',
      sources: [
        {
          path: '/vault/Microservices.md',
          source: {
            raw: '../All_about_Microservices.pdf',
            name: 'All_about_Microservices.pdf',
            exists: true,
            openable: true,
          },
        },
        {
          path: '/vault/Gone.md',
          source: { raw: '../Gone.epub', name: 'Gone.epub', exists: false, openable: false },
        },
        { path: '/vault/Plain.md' },
      ],
    });

    const originals = Array.from(el.querySelectorAll('[data-testid="original-source"]')).map((e) =>
      e.textContent?.trim(),
    );
    expect(originals).toEqual(['(All_about_Microservices.pdf)', '(Gone.epub, nicht gefunden)']);
  });

  it('marks uncited and section-less sources and warns about unverified citations', () => {
    const el = render({
      ...base,
      answer: 'ok',
      sources: [
        { path: '/vault/A.md', section: 'Setup', status: 'verified' },
        { path: '/vault/B.md', section: 'Missing', status: 'path_only' },
        { path: '/vault/C.md', status: 'context' },
      ],
      citation_check: {
        verified: 1,
        path_only: 1,
        context: 1,
        unverified: [{ path: 'docs/hallucinated.md', section: 'Fake' }],
      },
    });

    const notes = Array.from(el.querySelectorAll('[data-testid="citation-status"]')).map((e) =>
      e.textContent?.replace(/\s+/g, ' ').trim(),
    );
    expect(notes).toEqual(['· Abschnitt nicht im Kontext', '· nicht zitiert']);
    const warning = el.querySelector('[data-testid="unverified-citations"]');
    expect(warning?.textContent).toContain('1 Zitat ohne Beleg im Kontext');
    expect(warning?.textContent).toContain('docs/hallucinated.md#Fake');
  });

  it('shows no citation warning when all citations are grounded', () => {
    const el = render({
      ...base,
      answer: 'ok',
      sources: [{ path: '/vault/A.md', status: 'verified' }],
      citation_check: { verified: 1, path_only: 0, context: 0 },
    });

    expect(el.querySelector('[data-testid="unverified-citations"]')).toBeNull();
    expect(el.querySelector('[data-testid="citation-status"]')).toBeNull();
  });

  it('sanitizes HTML coming from the model', () => {
    const el = render({ ...base, answer: 'ok <img src="x" onerror="alert(1)"><script>alert(2)</script>' });

    expect(el.querySelector('script')).toBeNull();
    expect(el.querySelector('img')?.getAttribute('onerror')).toBeNull();
  });

  it('omits empty sections when Go sends null slices', () => {
    const el = render({ ...base, answer: 'Keine Belege.' });

    expect(el.textContent).not.toContain('Quellen');
    expect(el.textContent).not.toContain('Wissenslücken');
  });

  it('shows the response time when known', () => {
    expect(render({ ...base, answer: 'x' }, 190_532).textContent).toContain('Antwortzeit 3:11 min');
    expect(render({ ...base, answer: 'x' }).textContent).not.toContain('Antwortzeit');
  });
});

describe('formatDuration', () => {
  it('formats as m:ss', () => {
    expect(formatDuration(0)).toBe('0:00');
    expect(formatDuration(9_400)).toBe('0:09');
    expect(formatDuration(190_532)).toBe('3:11');
  });
});
