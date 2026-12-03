// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { A11yModule } from '@angular/cdk/a11y';
import {
  Component,
  computed,
  ElementRef,
  inject,
  input,
  linkedSignal,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmTextareaImports } from '@spartan-ng/helm/textarea';
import { ApiClient, ApiError } from '../core/api-client.service';

const INPUT_CLASS =
  'bg-background border-input focus-visible:ring-ring rounded-md border px-2 py-1 text-sm focus-visible:ring-2 focus-visible:outline-none';

/** Dialog that saves a question as template in the prompt collection (POST /api/ai/prompts). */
@Component({
  selector: 'app-save-template',
  imports: [A11yModule, HlmButtonImports, HlmTextareaImports],
  host: { '(document:keydown.escape)': 'closed.emit()' },
  template: `
    <div class="bg-background/80 fixed inset-0 z-40 backdrop-blur-sm" aria-hidden="true"></div>
    <section
      role="dialog"
      aria-modal="true"
      aria-labelledby="save-template-title"
      class="bg-background fixed inset-x-4 top-16 z-50 mx-auto max-w-xl rounded-lg border p-4 shadow-lg"
      cdkTrapFocus
      cdkTrapFocusAutoCapture
    >
      <form class="flex flex-col gap-3" (submit)="save($event)">
        <h2 id="save-template-title" class="font-semibold">Als Vorlage speichern</h2>
        <label class="flex flex-col gap-1 text-sm">
          <span class="font-medium">Name</span>
          <input
            type="text"
            name="label"
            [class]="inputClass"
            [value]="label()"
            (input)="label.set(valueOf($event))"
          />
        </label>
        <label class="flex flex-col gap-1 text-sm">
          <span class="font-medium">ID</span>
          <input
            type="text"
            name="id"
            class="font-mono"
            [class]="inputClass"
            [value]="id()"
            (input)="id.set(valueOf($event))"
          />
        </label>
        <label class="flex flex-col gap-1 text-sm">
          <span class="font-medium">Frage</span>
          <textarea
            #text
            hlmTextarea
            name="template"
            rows="4"
            [value]="template()"
            (input)="template.set(valueOf($event))"
          ></textarea>
        </label>
        <div class="flex flex-wrap items-center gap-2">
          <button hlmBtn variant="outline" size="sm" type="button" (click)="markPlaceholder()">
            Markierten Text als Platzhalter
          </button>
          <span class="text-muted-foreground text-xs" data-testid="template-vars">
            {{
              vars().length > 0
                ? 'Platzhalter: ' + vars().join(', ')
                : 'Platzhalter werden beim Verwenden der Vorlage abgefragt.'
            }}
          </span>
        </div>
        @if (error(); as message) {
          <p class="text-destructive text-sm" role="alert">{{ message }}</p>
        }
        <div class="flex justify-end gap-2">
          <button hlmBtn variant="ghost" size="sm" type="button" (click)="closed.emit()">
            Abbrechen
          </button>
          <button hlmBtn size="sm" type="submit" [disabled]="!complete()">Speichern</button>
        </div>
      </form>
    </section>
  `,
})
export class SaveTemplate {
  private readonly api = inject(ApiClient);

  readonly question = input.required<string>();
  readonly saved = output<void>();
  readonly closed = output<void>();

  protected readonly inputClass = INPUT_CLASS;
  protected readonly label = signal('');
  /** Proposed from the name until the name changes again; editable. */
  protected readonly id = linkedSignal(() => templateId(this.label()));
  protected readonly template = linkedSignal(() => this.question());
  protected readonly vars = computed(() => [
    ...new Set(Array.from(this.template().matchAll(/\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g), (m) => m[1])),
  ]);
  protected readonly error = signal<string | null>(null);
  private readonly busy = signal(false);
  protected readonly complete = computed(
    () =>
      !this.busy() && [this.label(), this.id(), this.template()].every((v) => v.trim().length > 0),
  );
  private readonly text = viewChild.required<ElementRef<HTMLTextAreaElement>>('text');

  protected valueOf(event: Event): string {
    return (event.target as HTMLInputElement | HTMLTextAreaElement).value;
  }

  /** Replaces the selected part of the question with a placeholder named after it. */
  protected markPlaceholder(): void {
    const { selectionStart: start, selectionEnd: end, value } = this.text().nativeElement;
    const selected = value.slice(start, end).trim();
    if (!selected) {
      this.error.set('Markiere zuerst den Teil der Frage, der ein Platzhalter werden soll.');
      return;
    }
    this.error.set(null);
    const name = asciiWords(selected).join('_') || 'platzhalter';
    this.template.set(`${value.slice(0, start)}{{${name}}}${value.slice(end)}`);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.complete()) {
      return;
    }
    const id = this.id().trim();
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.api.addTemplate({ id, label: this.label().trim(), template: this.template() });
      this.saved.emit();
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        this.id.set(nextId(id));
        this.error.set(`Die ID „${id}“ gibt es schon. Vorschlag: „${this.id()}“.`);
      } else {
        this.error.set(err instanceof Error ? err.message : String(err));
      }
    } finally {
      this.busy.set(false);
    }
  }
}

/** Proposes a preset id (lowercase letters, digits, '-') for a name. */
export function templateId(label: string): string {
  return asciiWords(label.toLowerCase()).join('-').slice(0, 60).replace(/-$/, '');
}

/** The next id to try when `id` is taken: `a` → `a-2` → `a-3`. */
export function nextId(id: string): string {
  const m = /^(.*)-(\d+)$/.exec(id);
  return m ? `${m[1]}-${Number(m[2]) + 1}` : `${id.slice(0, 60)}-2`;
}

const UMLAUTS: Record<string, string> = {
  ä: 'ae',
  ö: 'oe',
  ü: 'ue',
  Ä: 'Ae',
  Ö: 'Oe',
  Ü: 'Ue',
  ß: 'ss',
};

function asciiWords(text: string): string[] {
  return text.replace(/[äöüÄÖÜß]/g, (c) => UMLAUTS[c]).match(/[A-Za-z0-9]+/g) ?? [];
}
