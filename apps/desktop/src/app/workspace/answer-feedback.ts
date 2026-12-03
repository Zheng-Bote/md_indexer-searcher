// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, computed, inject, input, signal } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmTextareaImports } from '@spartan-ng/helm/textarea';
import { toast } from '@spartan-ng/brain/sonner';
import { ApiClient } from '../core/api-client.service';
import { Answer, AnswerRating } from '../core/api.types';
import { ExportMeta } from './answer-export';
import { WorkspaceService } from './workspace.service';

/** Rates an answer; the rating is stored locally and can be changed while the answer is shown. */
@Component({
  selector: 'app-answer-feedback',
  imports: [HlmButtonImports, HlmTextareaImports],
  template: `
    @if (available()) {
      <div class="flex flex-col gap-2">
        <div class="flex items-center gap-2" role="group" aria-label="Antwort bewerten">
          <span class="text-muted-foreground text-sm">War die Antwort gut?</span>
          @for (option of options; track option.rating) {
            <button
              hlmBtn
              size="sm"
              type="button"
              [variant]="rating() === option.rating ? 'default' : 'outline'"
              [attr.aria-label]="option.label"
              [attr.aria-pressed]="rating() === option.rating"
              [title]="option.label"
              [disabled]="saving()"
              (click)="save(option.rating)"
            >
              {{ option.icon }}
            </button>
          }
        </div>
        @if (rating(); as current) {
          <label class="text-muted-foreground text-xs" for="feedback-comment">
            Kommentar (optional, wird nur lokal gespeichert)
          </label>
          <div class="flex items-end gap-2">
            <textarea
              hlmTextarea
              id="feedback-comment"
              rows="2"
              class="flex-1"
              [value]="comment()"
              (input)="onInput($event)"
            ></textarea>
            <button
              hlmBtn
              variant="outline"
              size="sm"
              type="button"
              [disabled]="saving() || comment().trim() === savedComment()"
              (click)="save(current)"
            >
              Kommentar speichern
            </button>
          </div>
        }
      </div>
    }
  `,
})
export class AnswerFeedback {
  private readonly api = inject(ApiClient);
  private readonly workspace = inject(WorkspaceService);

  readonly answer = input.required<Answer>();
  readonly meta = input.required<ExportMeta>();

  protected readonly options = [
    { rating: 'up', icon: '👍', label: 'Gute Antwort' },
    { rating: 'down', icon: '👎', label: 'Schlechte Antwort' },
  ] as const;
  protected readonly rating = signal<AnswerRating['rating'] | null>(null);
  protected readonly comment = signal('');
  protected readonly savedComment = signal('');
  protected readonly saving = signal(false);
  /** md-api stores ratings for the open vault, so an answer from another vault cannot be rated. */
  protected readonly available = computed(
    () => this.workspace.ready() && this.workspace.settings().vault === this.meta().vault,
  );
  private id: string | undefined;

  protected onInput(event: Event): void {
    this.comment.set((event.target as HTMLTextAreaElement).value);
  }

  protected async save(rating: AnswerRating['rating']): Promise<void> {
    const answer = this.answer();
    const comment = this.comment().trim();
    this.saving.set(true);
    try {
      const saved = await this.api.rateAnswer({
        id: this.id,
        rating,
        comment,
        question: answer.question,
        answer: answer.answer,
        intent: answer.intent,
        model: answer.model,
        provider: answer.provider,
        mode_id: this.meta().mode,
        sources: (answer.sources ?? [])
          .filter((s) => s.status === 'verified' || s.status === 'path_only')
          .map(({ path, section }) => ({ path, section })),
      });
      this.id = saved.id;
      this.rating.set(rating);
      this.savedComment.set(comment);
      toast.success('Bewertung gespeichert');
    } catch (err) {
      toast.error('Bewertung nicht gespeichert', {
        description: err instanceof Error ? err.message : String(err),
      });
    } finally {
      this.saving.set(false);
    }
  }
}
