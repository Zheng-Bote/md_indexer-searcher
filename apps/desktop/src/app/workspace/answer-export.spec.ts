// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { TestBed } from '@angular/core/testing';
import { ask, save } from '@tauri-apps/plugin-dialog';
import { Answer } from '../core/api.types';
import { BackendService } from '../core/backend.service';
import { EMPTY_SETTINGS } from '../core/settings.service';
import { AnswerExport, answerMarkdown, exportFileName } from './answer-export';
import { WorkspaceService } from './workspace.service';

vi.mock('@tauri-apps/plugin-dialog', () => ({ ask: vi.fn(), save: vi.fn(), open: vi.fn() }));

// Same sample and expected text as internal/ai/export/export_test.go.
const sample: Answer = {
  question: 'Was nutzt der "AuthService" & <UserDB>?\nKurz.',
  answer: '\nDer AuthService nutzt die UserDatabase [Doc: docs/AuthService.md#Abhängigkeiten].\n',
  intent: 'entity',
  model: 'qwen3:30b',
  provider: 'ollama',
  locality: 'local',
  plan: { scope: [{ paths: ['docs/**'], tags: ['security'] }] },
  sources: [
    {
      path: 'docs/AuthService.md',
      section: 'Abhängigkeiten',
      status: 'verified',
      source: { raw: 'auth.pdf', name: 'auth.pdf', exists: true, openable: true },
    },
    { path: 'docs/UserDatabase.md', status: 'context' },
  ],
  gaps: [{ entity: 'AuthService', reason: 'no ADR linked or documented' }],
};

const expected = `---
type:
title: "Was nutzt der \\"AuthService\\" & <UserDB>? Kurz."
status:
notebook:
tags: []
uses: []
depends_on: []
contains: []
references: []
adr: []
relation: []
source: ""
model: "qwen3:30b"
provider: "ollama"
locality: "local"
intent: "entity"
mode: "adr-review"
vault: "/Users/me/vault"
scope: "docs/**, #security"
creation date: 2026-12-01 18:30
modification date: 2026-12-01 18:30:05
---

# Was nutzt der "AuthService" & <UserDB>? Kurz.

Der AuthService nutzt die UserDatabase [Doc: docs/AuthService.md#Abhängigkeiten].

## Quellen

- [Doc: docs/AuthService.md#Abhängigkeiten] (Originalquelle: auth.pdf)
- [Doc: docs/UserDatabase.md] – im Kontext, nicht zitiert

## Wissenslücken

- **AuthService**: no ADR linked or documented
`;

const meta = {
  date: new Date(2026, 11, 1, 18, 30, 5),
  vault: '/Users/me/vault',
  mode: 'adr-review',
};

describe('answerMarkdown', () => {
  it('matches the md-ai format', () => {
    expect(answerMarkdown(sample, meta)).toBe(expected);
  });

  it('suggests a valid file name', () => {
    expect(exportFileName('Was ist\nTCP/IP?')).toBe('Was ist TCP IP.md');
    expect(exportFileName('???')).toBe('Antwort.md');
  });
});

describe('AnswerExport', () => {
  const saveMarkdownExport = vi.fn();
  let el: HTMLElement;

  beforeEach(() => {
    vi.resetAllMocks();
    TestBed.configureTestingModule({
      providers: [
        { provide: BackendService, useValue: { saveMarkdownExport } },
        {
          provide: WorkspaceService,
          useValue: { settings: () => ({ ...EMPTY_SETTINGS, vault: '/vault' }) },
        },
      ],
    });
    const fixture = TestBed.createComponent(AnswerExport);
    fixture.componentRef.setInput('answer', sample);
    fixture.componentRef.setInput('meta', meta);
    fixture.detectChanges();
    el = fixture.nativeElement as HTMLElement;
  });

  async function click(label: string): Promise<void> {
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.includes(label))!
      .click();
    await new Promise((r) => setTimeout(r));
  }

  it('writes the file picked in the save dialog', async () => {
    vi.mocked(save).mockResolvedValue('/out/a.md');
    await click('Als Markdown exportieren');

    expect(saveMarkdownExport.mock.calls).toEqual([
      ['/out/a.md', answerMarkdown(sample, meta), '/vault', false],
    ]);
    expect(ask).not.toHaveBeenCalled();
  });

  it('writes nothing when the save dialog is cancelled', async () => {
    vi.mocked(save).mockResolvedValue(null);
    await click('Als Markdown exportieren');

    expect(saveMarkdownExport).not.toHaveBeenCalled();
  });

  it.each([true, false])(
    'asks before writing into the vault (confirmed: %s)',
    async (confirmed) => {
      vi.mocked(save).mockResolvedValue('/vault/a.md');
      vi.mocked(ask).mockResolvedValue(confirmed);
      saveMarkdownExport.mockRejectedValueOnce('inside_vault');
      await click('Als Markdown exportieren');

      expect(ask).toHaveBeenCalledTimes(1);
      expect(saveMarkdownExport.mock.calls.map((c) => c[3])).toEqual(
        confirmed ? [false, true] : [false],
      );
    },
  );

  it('copies the same Markdown to the clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    await click('In Zwischenablage kopieren');
    vi.unstubAllGlobals();

    expect(writeText).toHaveBeenCalledWith(answerMarkdown(sample, meta));
  });
});
