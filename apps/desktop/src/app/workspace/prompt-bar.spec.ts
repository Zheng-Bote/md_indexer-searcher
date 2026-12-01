// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ApiClient } from '../core/api-client.service';
import { PromptPreset } from '../core/api.types';
import { fillTemplate, PromptBar } from './prompt-bar';
import { WorkspaceService } from './workspace.service';

const presets: PromptPreset[] = [
  { id: 'adr-review', label: 'ADR kritisch prüfen', kind: 'mode', source: 'global' },
  { id: 'short', label: 'Kurz und knapp', kind: 'mode', source: 'global' },
  {
    id: 'compare',
    label: 'Vergleich',
    kind: 'template',
    template: 'Was unterscheidet {{a}} und {{b}}?',
    vars: ['a', 'b'],
    source: 'global',
  },
];

describe('PromptBar', () => {
  let fixture: ComponentFixture<PromptBar>;
  let el: HTMLElement;
  let selected: ReturnType<typeof signal<string>>;
  let applied: string[];

  async function create(prompts: PromptPreset[] | null, fail = false): Promise<void> {
    selected = signal('');
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ApiClient,
          useValue: {
            listPrompts: fail
              ? vi.fn().mockRejectedValue(new Error('501'))
              : vi.fn().mockResolvedValue({ prompts }),
          },
        },
        {
          provide: WorkspaceService,
          useValue: {
            ready: signal(true),
            selectedMode: selected,
            selectMode: (id: string) => selected.set(id),
            scopeFilter: signal({ paths: [], tags: [] }),
          },
        },
      ],
    });
    fixture = TestBed.createComponent(PromptBar);
    applied = [];
    fixture.componentInstance.templateApplied.subscribe((t) => applied.push(t));
    el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  const select = (testid: string, value: string) => {
    const s = el.querySelector(`[data-testid="${testid}"]`) as HTMLSelectElement;
    s.value = value;
    s.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  };
  const type = (v: string, value: string) => {
    const input = el.querySelector(`[data-var="${v}"]`) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  };
  const applyButton = () =>
    Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('übernehmen'))!;

  it('lists modes with "Standard" first and remembers the selection', async () => {
    await create(presets);
    const options = Array.from(el.querySelectorAll('[data-testid="mode-select"] option')).map((o) =>
      o.textContent?.trim(),
    );
    expect(options).toEqual(['Standard', 'ADR kritisch prüfen', 'Kurz und knapp']);

    select('mode-select', 'short');
    expect(selected()).toBe('short');
  });

  it('shows the scope of the selected mode', async () => {
    await create([
      ...presets,
      {
        id: 'books',
        label: 'Nur Rust',
        kind: 'mode',
        scope: { paths: ['Rust/**'], tags: ['rust'] },
        source: 'global',
      },
    ]);
    expect(el.querySelector('[data-testid="mode-scope"]')).toBeNull();
    select('mode-select', 'books');
    expect(el.querySelector('[data-testid="mode-scope"]')?.textContent?.trim()).toBe(
      'Suchbereich des Modus: Rust/** #rust',
    );
  });

  it('fills a template and blocks it until every placeholder has a value', async () => {
    await create(presets);
    select('template-select', 'compare');
    expect(applyButton().disabled).toBe(true);

    type('a', ' Kafka ');
    expect(applyButton().disabled).toBe(true);
    expect(el.querySelector('[data-var="b"]')?.getAttribute('aria-invalid')).toBe('true');

    type('b', 'NATS');
    applyButton().click();
    fixture.detectChanges();

    expect(applied).toEqual(['Was unterscheidet Kafka und NATS?']);
    expect(el.querySelector('[data-testid="template-form"]')).toBeNull();
  });

  it('reloads the collection when a dropdown gets focus', async () => {
    await create(presets);
    const api = TestBed.inject(ApiClient) as unknown as { listPrompts: ReturnType<typeof vi.fn> };
    api.listPrompts.mockResolvedValue({
      prompts: [...presets, { id: 'new', label: 'Neu', kind: 'mode', source: 'global' }],
    });

    el.querySelector('[data-testid="mode-select"]')!.dispatchEvent(new Event('focus'));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el.querySelector('[data-testid="mode-select"]')?.textContent).toContain('Neu');
  });

  it('stays hidden without a collection or AI endpoint', async () => {
    await create(null);
    expect(el.querySelector('[data-testid="prompt-bar"]')).toBeNull();
    TestBed.resetTestingModule();
    await create(presets, true);
    expect(el.querySelector('[data-testid="prompt-bar"]')).toBeNull();
  });
});

describe('fillTemplate', () => {
  it('replaces known placeholders and keeps unknown ones', () => {
    expect(fillTemplate('{{a}} vs {{ b }} and {{c}}', { a: ' x ', b: 'y' })).toBe(
      'x vs y and {{c}}',
    );
  });
});
