// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { BackendStatus, VersionStatus } from '../core/backend.service';
import { BackendNotice, UpdateBadge } from './backend-status';
import { WorkspaceService } from './workspace.service';

describe('UpdateBadge & BackendNotice', () => {
  let version: ReturnType<typeof signal<VersionStatus | null>>;
  let status: ReturnType<typeof signal<BackendStatus>>;
  let openRelease: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    version = signal<VersionStatus | null>(null);
    status = signal<BackendStatus>({
      state: 'idle',
      vault: null,
      apiBaseUrl: null,
      message: null,
      logTail: [],
    });
    openRelease = vi.fn().mockResolvedValue(undefined);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: WorkspaceService,
          useValue: {
            version,
            status,
            openRelease,
          },
        },
      ],
    });
  });

  it('renders nothing while no update is available', () => {
    const fixture = TestBed.createComponent(UpdateBadge);
    const el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();
    expect(el.querySelector('button')).toBeNull();

    version.set({
      current: '0.5.0',
      latest: '0.5.0',
      updateAvailable: false,
      releaseUrl: 'https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.5.0',
    });
    fixture.detectChanges();
    expect(el.querySelector('button')).toBeNull();
  });

  it('shows the clickable badge and opens the release URL when a newer version exists', () => {
    version.set({
      current: '0.5.0',
      latest: '0.6.0',
      updateAvailable: true,
      releaseUrl: 'https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0',
    });
    const fixture = TestBed.createComponent(UpdateBadge);
    const el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();

    const button = el.querySelector('button');
    expect(button).not.toBeNull();
    expect(button?.textContent?.trim()).toBe('Neuere Version v0.6.0 verfügbar');

    button?.click();
    expect(openRelease).toHaveBeenCalledWith(
      'https://github.com/Zheng-Bote/md_indexer-searcher/releases/tag/v0.6.0',
    );
  });

  it('renders a live progress bar with percentage during vault indexing', () => {
    status.set({
      state: 'indexing',
      vault: '/vault',
      apiBaseUrl: null,
      message: null,
      progress: { phase: 'embeddings', done: 64, total: 256 },
      logTail: [],
    });
    const fixture = TestBed.createComponent(BackendNotice);
    const el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();

    const bar = el.querySelector('[role="progressbar"]');
    expect(bar).not.toBeNull();
    expect(bar?.getAttribute('aria-valuenow')).toBe('64');
    expect(bar?.getAttribute('aria-valuemax')).toBe('256');
    expect(el.textContent).toContain('Embeddings werden berechnet');
    expect(el.textContent).toContain('64 / 256 (25%)');
  });
});
