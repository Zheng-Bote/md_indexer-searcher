// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, inject, input } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { toast } from '@spartan-ng/brain/sonner';
import { ask, save } from '@tauri-apps/plugin-dialog';
import { Answer, CitationStatus, SourceCitation } from '../core/api.types';
import { BackendService, INSIDE_VAULT } from '../core/backend.service';
import { WorkspaceService } from './workspace.service';

/** Context of an answer that the answer itself does not carry. */
export interface ExportMeta {
  date: Date;
  vault: string | null;
  mode: string;
}

/** Saves an answer as a Markdown file or copies the same Markdown to the clipboard. */
@Component({
  selector: 'app-answer-export',
  imports: [HlmButtonImports],
  template: `
    <div class="flex flex-wrap gap-2">
      <button hlmBtn variant="outline" size="sm" type="button" (click)="saveFile()">
        Als Markdown exportieren
      </button>
      <button hlmBtn variant="outline" size="sm" type="button" (click)="copy()">
        In Zwischenablage kopieren (Markdown)
      </button>
    </div>
  `,
})
export class AnswerExport {
  private readonly backend = inject(BackendService);
  private readonly workspace = inject(WorkspaceService);

  readonly answer = input.required<Answer>();
  readonly meta = input.required<ExportMeta>();

  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(answerMarkdown(this.answer(), this.meta()));
      toast.success('Antwort als Markdown kopiert');
    } catch (err) {
      toast.error('Kopieren fehlgeschlagen', { description: String(err) });
    }
  }

  protected async saveFile(): Promise<void> {
    const content = answerMarkdown(this.answer(), this.meta());
    try {
      const path = await save({
        title: 'Antwort als Markdown exportieren',
        defaultPath: exportFileName(this.answer().question),
        filters: [{ name: 'Markdown', extensions: ['md'] }],
      });
      if (path && (await this.write(path, content))) {
        toast.success('Antwort exportiert', { description: path });
      }
    } catch (err) {
      toast.error('Export fehlgeschlagen', { description: String(err) });
    }
  }

  /** Writes the file; a target inside the open vault only after confirmation. False if declined. */
  private async write(path: string, content: string): Promise<boolean> {
    const vault = this.workspace.settings().vault;
    try {
      await this.backend.saveMarkdownExport(path, content, vault, false);
      return true;
    } catch (err) {
      if (err !== INSIDE_VAULT) {
        throw err;
      }
    }
    const confirmed = await ask(
      'Der Zielordner liegt im geöffneten Vault. Die Datei wird dann als Vault-Dokument indexiert und kann in späteren Antworten als Quelle erscheinen.',
      {
        title: 'In den Vault exportieren?',
        kind: 'warning',
        okLabel: 'Trotzdem speichern',
        cancelLabel: 'Abbrechen',
      },
    );
    if (confirmed) {
      await this.backend.saveMarkdownExport(path, content, vault, true);
    }
    return confirmed;
  }
}

/** Fields of the vault's note template that the user fills in after the export. */
const NOTE_FIELDS = `status:
notebook:
tags: []
uses: []
depends_on: []
contains: []
references: []
adr: []
relation: []
source: ""
`;

/** Renders an answer in the format of `md-ai ask --out` (internal/ai/export/export.go). */
export function answerMarkdown(answer: Answer, meta: ExportMeta): string {
  // JSON strings are valid double-quoted YAML scalars.
  const field = (key: string, value: string | null | undefined) =>
    value ? `${key}: ${JSON.stringify(value)}\n` : '';
  const scope = (answer.plan?.scope ?? []).flatMap((s) => [
    ...(s.paths ?? []),
    ...(s.tags ?? []).map((t) => `#${t}`),
  ]);
  const modified = localDateTime(meta.date);
  let out =
    '---\ntype:\n' +
    field('title', oneLine(answer.question)) +
    NOTE_FIELDS +
    field('model', answer.model) +
    field('provider', answer.provider) +
    field('locality', answer.locality) +
    field('intent', answer.intent) +
    field('mode', meta.mode) +
    field('vault', meta.vault) +
    // Text, not a list: md-indexer reads front matter lists of typed notes as entity relations.
    field('scope', scope.join(', ')) +
    `creation date: ${modified.slice(0, 16)}\nmodification date: ${modified}\n` +
    `---\n\n# ${oneLine(answer.question)}\n\n${answer.answer.trim()}\n`;

  if (answer.sources?.length) {
    out += `\n## Quellen\n\n${answer.sources.map(sourceLine).join('')}`;
  }
  if (answer.gaps?.length) {
    out += `\n## Wissenslücken\n\n`;
    out += answer.gaps.map((g) => `- **${g.entity}**: ${g.reason}\n`).join('');
  }
  return out;
}

/** Suggested file name: the question without characters that file systems or wikilinks reject. */
export function exportFileName(question: string): string {
  const name = oneLine(question.replace(/[\\/:*?"<>|#^[\]]/g, ' '))
    .slice(0, 80)
    .replace(/^[. ]+|[. ]+$/g, '');
  return `${name || 'Antwort'}.md`;
}

const STATUS_NOTES: Partial<Record<CitationStatus, string>> = {
  path_only: 'zitierter Abschnitt nicht im Kontext',
  context: 'im Kontext, nicht zitiert',
};

function sourceLine(s: SourceCitation): string {
  const original = s.source?.name ? ` (Originalquelle: ${s.source.name})` : '';
  const note = s.status && STATUS_NOTES[s.status];
  return `- [Doc: ${s.path}${s.section ? `#${s.section}` : ''}]${original}${note ? ` – ${note}` : ''}\n`;
}

function oneLine(text: string): string {
  return text.trim().replace(/\s+/g, ' ');
}

/** Local time as `YYYY-MM-DD HH:mm:ss`. */
function localDateTime(date: Date): string {
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return local.toISOString().slice(0, 19).replace('T', ' ');
}
