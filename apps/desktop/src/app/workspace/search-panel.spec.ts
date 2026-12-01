// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ApiClient } from '../core/api-client.service';
import { SearchPanel } from './search-panel';
import { WorkspaceService } from './workspace.service';

describe('SearchPanel', () => {
  let search: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    search = vi.fn().mockResolvedValue([
      {
        document_id: 'doc-1',
        path: '/vault/MQTT/Broker.md',
        title: 'Broker',
        snippet: 'Mosquitto broker setup',
        rank: -1.5,
        source: {
          raw: '../MQTT_Essentials.pdf',
          name: 'MQTT_Essentials.pdf',
          path: '/MQTT_Essentials.pdf',
          exists: true,
          openable: true,
        },
      },
    ]);

    TestBed.configureTestingModule({
      providers: [
        {
          provide: ApiClient,
          useValue: {
            search,
            documentByPath: vi.fn().mockResolvedValue({
              id: 'doc-1',
              path: '/vault/MQTT/Broker.md',
              title: 'Broker',
              markdown: '# Broker',
              links: null,
            }),
            backlinks: vi.fn().mockResolvedValue(['Client']),
          },
        },
        {
          provide: WorkspaceService,
          useValue: {
            ready: signal(true),
          },
        },
      ],
    });
  });

  it('searches notes via FTS and opens the selected document with backlinks', async () => {
    const fixture = TestBed.createComponent(SearchPanel);
    const el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();

    const input = el.querySelector('#vault-search') as HTMLInputElement;
    input.value = 'mqtt';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(search).toHaveBeenCalledWith('mqtt');
    const hitBtn = el.querySelector('[data-testid="search-results"] button') as HTMLButtonElement;
    expect(hitBtn.textContent).toContain('Broker');
    expect(hitBtn.querySelector('[data-testid="original-source"]')?.textContent?.trim()).toBe(
      '(MQTT_Essentials.pdf)',
    );

    hitBtn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el.querySelector('[role="dialog"] article h1')?.textContent).toBe('Broker');
    expect(el.querySelector('[data-testid="document-backlinks"]')?.textContent).toContain('Client');
  });
});
