// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ApiClient } from '../core/api-client.service';
import { GapReport } from '../core/api.types';
import { GapReportPanel } from './gap-report-panel';
import { WorkspaceService } from './workspace.service';

const report: GapReport = {
  documents: 3,
  categories: [
    {
      id: 'missing_documents',
      label: 'Ohne eigenes Dokument',
      total: 2,
      findings: [
        {
          name: 'Gateway',
          documents: [{ path: '/v/A.md', title: 'A' }],
          document_count: 4,
        },
      ],
    },
    { id: 'broken_links', label: 'Links ins Leere', total: 0, findings: [] },
  ],
};

describe('GapReportPanel', () => {
  const gapReport = vi.fn();
  const ready = signal(true);
  let fixture: ComponentFixture<GapReportPanel>;
  let el: HTMLElement;

  beforeEach(() => {
    gapReport.mockReset();
    ready.set(true);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ApiClient,
          useValue: {
            gapReport,
            documentByPath: async (path: string) => ({
              id: 'a',
              path,
              title: 'A',
              markdown: '# Inhalt',
              links: null,
            }),
          },
        },
        { provide: WorkspaceService, useValue: { ready } },
      ],
    });
    fixture = TestBed.createComponent(GapReportPanel);
    fixture.detectChanges();
    el = fixture.nativeElement as HTMLElement;
  });

  async function click(label: string): Promise<void> {
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === label)!
      .click();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('lists the findings and opens an affected document', async () => {
    gapReport.mockResolvedValue(report);
    await click('Prüfen');

    const text = el.textContent!.replace(/\s+/g, ' ');
    expect(text).toContain('Ohne eigenes Dokument (2)');
    expect(text).toContain('und 3 weiteren');
    expect(text).toContain('… und 1 weitere');
    expect(text).toContain('Links ins Leere: keine');

    await click('A');
    expect(el.querySelector('[role="dialog"] article')?.textContent).toContain('Inhalt');
  });

  it('drops the report when the vault changes', async () => {
    gapReport.mockResolvedValue(report);
    await click('Prüfen');
    ready.set(false);
    await fixture.whenStable();

    expect(el.querySelector('details')).toBeNull();
  });

  it('shows errors', async () => {
    gapReport.mockRejectedValue(new Error('kaputt'));
    await click('Prüfen');

    expect(el.querySelector('[role="alert"]')?.textContent).toContain('kaputt');
  });
});
