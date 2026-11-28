// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { VersionStatus } from '../core/backend.service';
import { UpdateBadge } from './backend-status';
import { WorkspaceService } from './workspace.service';

describe('UpdateBadge', () => {
  let version: ReturnType<typeof signal<VersionStatus | null>>;
  let openRelease: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    version = signal<VersionStatus | null>(null);
    openRelease = vi.fn().mockResolvedValue(undefined);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: WorkspaceService,
          useValue: {
            version,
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
});
