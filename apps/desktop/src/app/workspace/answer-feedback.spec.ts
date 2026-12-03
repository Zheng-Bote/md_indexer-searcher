// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ApiClient } from '../core/api-client.service';
import { Answer } from '../core/api.types';
import { EMPTY_SETTINGS } from '../core/settings.service';
import { AnswerFeedback } from './answer-feedback';
import { WorkspaceService } from './workspace.service';

const answer: Answer = {
  question: 'Frage?',
  answer: 'Antwort',
  intent: 'search',
  model: 'm',
  provider: 'ollama',
  sources: [
    { path: '/v/A.md', section: 'S', snippet: 'x', status: 'verified' },
    { path: '/v/B.md', status: 'context' },
  ],
};

describe('AnswerFeedback', () => {
  const rateAnswer = vi.fn();
  const settings = signal({ ...EMPTY_SETTINGS, vault: '/v' });
  let fixture: ComponentFixture<AnswerFeedback>;
  let el: HTMLElement;

  beforeEach(() => {
    rateAnswer.mockReset().mockResolvedValue({ id: 'abc' });
    settings.set({ ...EMPTY_SETTINGS, vault: '/v' });
    TestBed.configureTestingModule({
      providers: [
        { provide: ApiClient, useValue: { rateAnswer } },
        { provide: WorkspaceService, useValue: { ready: signal(true), settings } },
      ],
    });
    fixture = TestBed.createComponent(AnswerFeedback);
    fixture.componentRef.setInput('answer', answer);
    fixture.componentRef.setInput('meta', { date: new Date(), vault: '/v', mode: 'short' });
    fixture.detectChanges();
    el = fixture.nativeElement as HTMLElement;
  });

  async function click(selector: string): Promise<void> {
    el.querySelector<HTMLButtonElement>(selector)!.click();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('stores the rating with the cited sources and changes it afterwards', async () => {
    await click('[aria-label="Gute Antwort"]');
    expect(rateAnswer).toHaveBeenLastCalledWith({
      id: undefined,
      rating: 'up',
      comment: '',
      question: 'Frage?',
      answer: 'Antwort',
      intent: 'search',
      model: 'm',
      provider: 'ollama',
      mode_id: 'short',
      sources: [{ path: '/v/A.md', section: 'S' }],
    });
    expect(el.querySelector('[aria-pressed="true"]')?.textContent).toContain('👍');

    const comment = el.querySelector('textarea')!;
    comment.value = 'Quelle fehlt';
    comment.dispatchEvent(new Event('input'));
    await click('[aria-label="Schlechte Antwort"]');
    expect(rateAnswer).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: 'abc', rating: 'down', comment: 'Quelle fehlt' }),
    );
  });

  it('does not show a rating that was not stored', async () => {
    rateAnswer.mockRejectedValue(new Error('kaputt'));
    await click('[aria-label="Gute Antwort"]');
    expect(el.querySelector('[aria-pressed="true"]')).toBeNull();
  });

  it('is hidden when another vault is open', () => {
    settings.set({ ...EMPTY_SETTINGS, vault: '/other' });
    fixture.detectChanges();
    expect(el.querySelector('button')).toBeNull();
  });
});
