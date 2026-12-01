// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ApiClient } from '../core/api-client.service';
import { ScopeFilterBar } from './scope-filter';
import { ScopeFilter, WorkspaceService } from './workspace.service';

describe('ScopeFilterBar', () => {
  let fixture: ComponentFixture<ScopeFilterBar>;
  let el: HTMLElement;
  let filter: ReturnType<typeof signal<ScopeFilter>>;

  async function create(fail = false): Promise<void> {
    filter = signal<ScopeFilter>({ paths: [], tags: [] });
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ApiClient,
          useValue: {
            listFolders: fail
              ? vi.fn().mockRejectedValue(new Error('down'))
              : vi.fn().mockResolvedValue({
                  folders: [
                    { path: 'Rust', documents: 13 },
                    { path: 'Rust/md', documents: 13 },
                  ],
                }),
            listTags: fail
              ? vi.fn().mockRejectedValue(new Error('down'))
              : vi.fn().mockResolvedValue({ tags: [{ name: 'security', documents: 4 }] }),
          },
        },
        {
          provide: WorkspaceService,
          useValue: {
            ready: signal(true),
            scopeFilter: filter,
            addScope: (kind: keyof ScopeFilter, v: string) =>
              filter.update((f) => ({ ...f, [kind]: [...f[kind], v.trim().replace(/^#/, '')] })),
            removeScope: (kind: keyof ScopeFilter, v: string) =>
              filter.update((f) => ({ ...f, [kind]: f[kind].filter((x) => x !== v) })),
            clearScope: () => filter.set({ paths: [], tags: [] }),
          },
        },
      ],
    });
    fixture = TestBed.createComponent(ScopeFilterBar);
    el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();
    // Both lists load in parallel; let the settled promises resolve.
    await new Promise((resolve) => setTimeout(resolve));
    fixture.detectChanges();
  }

  const enter = (testid: string, value: string) => {
    const input = el.querySelector(`[data-testid="${testid}"]`) as HTMLInputElement;
    input.value = value;
    const event = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true });
    input.dispatchEvent(event);
    fixture.detectChanges();
    return event;
  };

  it('suggests folders and tags with their document counts', async () => {
    await create();
    const folders = Array.from(el.querySelectorAll('#scope-folder-options option')).map(
      (o) => `${(o as HTMLOptionElement).value}: ${o.textContent?.trim()}`,
    );
    expect(folders).toEqual(['Rust: 13 Dokumente', 'Rust/md: 13 Dokumente']);
    expect(el.querySelector('#scope-tag-options option')?.getAttribute('value')).toBe('security');
    expect(el.querySelector('[data-testid="scope-chips"]')).toBeNull();
  });

  it('adds folders and tags on Enter without submitting, and removes them again', async () => {
    await create();
    const event = enter('scope-folder', 'Rust');
    enter('scope-tag', '#security');

    expect(event.defaultPrevented).toBe(true);
    expect(filter()).toEqual({ paths: ['Rust'], tags: ['security'] });
    expect((el.querySelector('[data-testid="scope-folder"]') as HTMLInputElement).value).toBe('');
    const chips = el.querySelector('[data-testid="scope-chips"]')!;
    expect(chips.textContent).toContain('Ordner Rust');
    expect(chips.textContent).toContain('#security');

    (el.querySelector('[aria-label="Ordner Rust entfernen"]') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(filter()).toEqual({ paths: [], tags: ['security'] });

    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Alle entfernen'))!
      .click();
    fixture.detectChanges();
    expect(filter()).toEqual({ paths: [], tags: [] });
  });

  it('stays hidden without folders, tags and filter', async () => {
    await create(true);
    expect(el.querySelector('[data-testid="scope-filter"]')).toBeNull();
  });
});
