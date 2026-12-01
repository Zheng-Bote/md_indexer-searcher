// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { EMPTY_SETTINGS } from '../core/settings.service';
import { folderName, VaultPicker } from './vault-picker';
import { WorkspaceService } from './workspace.service';

function render(vault: string | null): HTMLElement {
  TestBed.configureTestingModule({
    providers: [
      {
        provide: WorkspaceService,
        useValue: {
          settings: signal({ ...EMPTY_SETTINGS, vault }),
          stats: signal(null),
          unindexed: signal(false),
          status: signal({ state: 'ready' }),
        },
      },
    ],
  });
  const fixture = TestBed.createComponent(VaultPicker);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}

describe('VaultPicker', () => {
  it('shows the folder name and the full, untruncated path', () => {
    const el = render('/Volumes/1TB_NVME/Documents/obsidian-snippets');
    const box = el.querySelector('[data-testid="vault-path"]')!;
    const lines = Array.from(box.querySelectorAll('p')).map((p) => p.textContent?.trim());

    expect(lines).toEqual(['obsidian-snippets', '/Volumes/1TB_NVME/Documents/obsidian-snippets']);
    expect(box.querySelector('.truncate')).toBeNull();
    expect(box.getAttribute('aria-labelledby')).toBe('vault-label');
  });

  it('says that no vault is selected', () => {
    const el = render(null);
    expect(el.querySelector('[data-testid="vault-path"]')?.textContent?.trim()).toBe(
      'Kein Vault ausgewählt',
    );
  });
});

describe('folderName', () => {
  it('returns the last path segment for POSIX and Windows paths', () => {
    expect(folderName('/Volumes/1TB_NVME/Documents/eBooks')).toBe('eBooks');
    expect(folderName('/Volumes/1TB_NVME/Documents/eBooks/')).toBe('eBooks');
    expect(folderName('C:\\Users\\me\\Notes')).toBe('Notes');
    expect(folderName('/')).toBe('/');
  });
});
