// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ApiClient, ApiError } from '../core/api-client.service';
import { Answer, ModelInfo, ModelRef } from '../core/api.types';
import { EMPTY_SETTINGS } from '../core/settings.service';
import { AskPanel, describeError } from './ask-panel';
import { ContextBudget } from './model-options';
import { ScopeFilter, WorkspaceService } from './workspace.service';

const answer = (text: string): Answer => ({
  question: 'q',
  answer: text,
  intent: 'architecture',
  model: 'qwen3:14b',
  sources: [{ path: '/vault/Old Source.md', section: 'Alt' }],
  gaps: null,
});

describe('AskPanel', () => {
  let ask: ReturnType<typeof vi.fn>;
  let listPrompts: ReturnType<typeof vi.fn>;
  let fixture: ComponentFixture<AskPanel>;
  let el: HTMLElement;
  let answerModel: ReturnType<typeof signal<ModelRef | null>>;
  let consent: ReturnType<typeof signal<ReadonlySet<string>>>;
  let answerBlocked: ReturnType<typeof signal<boolean>>;
  let refreshModels: ReturnType<typeof vi.fn>;
  let budget: ReturnType<typeof signal<ContextBudget | null>>;
  let mode: ReturnType<typeof signal<string>>;
  let scope: ReturnType<typeof signal<ScopeFilter>>;
  const models = signal<ModelInfo[]>([
    { name: 'qwen3:14b', size: 1, provider: 'ollama', locality: 'local', kind: 'generation' },
    {
      name: 'claude-opus-5-5',
      size: 0,
      provider: 'claude',
      provider_name: 'Claude',
      locality: 'cloud',
      kind: 'generation',
    },
  ]);

  beforeEach(() => {
    ask = vi.fn();
    listPrompts = vi.fn().mockResolvedValue({ prompts: null });
    answerModel = signal<ModelRef | null>(null);
    consent = signal<ReadonlySet<string>>(new Set());
    answerBlocked = signal(false);
    budget = signal<ContextBudget | null>(null);
    mode = signal('');
    scope = signal<ScopeFilter>({ paths: [], tags: [] });
    refreshModels = vi.fn().mockResolvedValue(undefined);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ApiClient,
          useValue: {
            ask,
            listPrompts,
            addTemplate: vi.fn().mockResolvedValue({}),
            listFolders: vi.fn().mockResolvedValue({ folders: null }),
            listTags: vi.fn().mockResolvedValue({ tags: null }),
            documentByPath: vi.fn(async (path: string) => ({
              id: 'o',
              path,
              title: 'Old Source',
              markdown: '# Old Source',
              links: null,
            })),
          },
        },
        {
          provide: WorkspaceService,
          useValue: {
            ready: signal(true),
            answerBlocked,
            refreshModels,
            models,
            settings: () => ({ ...EMPTY_SETTINGS, answerModel: answerModel() }),
            contextBudget: budget,
            selectedMode: mode,
            scopeFilter: scope,
            cloudConsent: consent,
            grantCloudConsent: (p: string) => consent.update((c) => new Set(c).add(p)),
          },
        },
      ],
    });
    fixture = TestBed.createComponent(AskPanel);
    el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();
  });

  async function submit(question: string): Promise<void> {
    const textarea = el.querySelector('textarea')!;
    textarea.value = question;
    textarea.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    fixture.detectChanges();
  }

  async function settle(): Promise<void> {
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('clears the previous answer while the next question is pending', async () => {
    ask.mockResolvedValueOnce(answer('Alte Antwort'));
    await submit('erste Frage');
    await settle();
    expect(el.textContent).toContain('Alte Antwort');

    let resolve!: (a: Answer) => void;
    ask.mockReturnValueOnce(new Promise<Answer>((r) => (resolve = r)));
    await submit('zweite Frage');

    expect(el.textContent).not.toContain('Alte Antwort');
    expect(el.textContent).not.toContain('Old Source.md');
    expect(el.querySelector('textarea')!.value).toBe('zweite Frage');

    resolve(answer('Neue Antwort'));
    await settle();
    expect(el.textContent).toContain('Neue Antwort');
  });

  it('shows only the error when the next question fails', async () => {
    ask.mockResolvedValueOnce(answer('Alte Antwort'));
    await submit('erste Frage');
    await settle();

    ask.mockRejectedValueOnce(new Error('timeout'));
    await submit('zweite Frage');
    await settle();

    expect(el.textContent).toContain('Frage fehlgeschlagen');
    expect(el.textContent).not.toContain('Alte Antwort');
  });

  it('opens a source in the viewer and returns to the unchanged answer', async () => {
    ask.mockResolvedValueOnce(answer('Alte Antwort'));
    await submit('erste Frage');
    await settle();

    const sourceButton = el.querySelector('app-answer-view li button') as HTMLButtonElement;
    sourceButton.focus();
    sourceButton.click();
    await settle();
    expect(el.querySelector('[role="dialog"] article h1')?.textContent).toBe('Old Source');

    (
      Array.from(el.querySelectorAll('[role="dialog"] button')).find(
        (b) => b.textContent?.trim() === 'Schließen',
      ) as HTMLButtonElement
    ).click();
    await settle();

    expect(el.querySelector('[role="dialog"]')).toBeNull();
    expect(el.textContent).toContain('Alte Antwort');
    expect(ask).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(el.querySelector('app-answer-view li button'));
  });

  it('asks for consent before the first question to a cloud model and sends the model along', async () => {
    answerModel.set({ provider: 'claude', name: 'claude-opus-5-5' });
    ask.mockResolvedValue({ ...answer('Cloud-Antwort'), provider: 'claude', locality: 'cloud' });

    await submit('erste Frage');
    expect(ask).not.toHaveBeenCalled();
    expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain('Claude');

    (
      Array.from(el.querySelectorAll('[role="alertdialog"] button')).find(
        (b) => b.textContent?.trim() === 'Senden',
      ) as HTMLButtonElement
    ).click();
    await settle();
    expect(ask).toHaveBeenCalledWith(
      'erste Frage',
      {
        provider: 'claude',
        name: 'claude-opus-5-5',
      },
      expect.objectContaining({
        signal: expect.any(AbortSignal),
        onToken: expect.any(Function),
      }),
    );
    expect(el.textContent).toContain('Cloud · Claude');

    await submit('zweite Frage');
    await settle();
    expect(ask).toHaveBeenCalledTimes(2);
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
  });

  it('sends local questions without consent', async () => {
    answerModel.set({ provider: 'ollama', name: 'qwen3:14b' });
    ask.mockResolvedValue(answer('lokal'));

    await submit('Frage');
    await settle();

    expect(ask).toHaveBeenCalledWith(
      'Frage',
      { provider: 'ollama', name: 'qwen3:14b' },
      expect.objectContaining({
        signal: expect.any(AbortSignal),
        onToken: expect.any(Function),
      }),
    );
    expect(el.textContent).toContain('Lokal');
    expect(refreshModels).toHaveBeenCalledTimes(1);
  });

  it('sends the selected mode with the question', async () => {
    answerModel.set({ provider: 'ollama', name: 'qwen3:14b' });
    ask.mockResolvedValue(answer('lokal'));
    mode.set('adr-review');

    await submit('Frage');
    await settle();

    expect(ask.mock.calls[0][2].modeId).toBe('adr-review');
  });

  it('sends the scope filter with the question', async () => {
    answerModel.set({ provider: 'ollama', name: 'qwen3:14b' });
    ask.mockResolvedValue(answer('lokal'));
    scope.set({ paths: ['Rust'], tags: ['security'] });

    await submit('Frage');
    await settle();

    expect(ask.mock.calls[0][2].scope).toEqual({ paths: ['Rust'], tags: ['security'] });
  });

  it('sends only an automatic context budget with the question', async () => {
    answerModel.set({ provider: 'ollama', name: 'qwen3:14b' });
    ask.mockResolvedValue(answer('lokal'));

    budget.set({ tokens: 7000, source: 'auto' });
    await submit('Frage 1');
    await settle();
    budget.set({ tokens: 8000, source: 'config' });
    await submit('Frage 2');
    await settle();

    expect(ask.mock.calls[0][2].maxContextTokens).toBe(7000);
    expect(ask.mock.calls[1][2].maxContextTokens).toBeUndefined();
  });

  it('streams tokens live and cancels an in-flight question when Abbrechen is clicked', async () => {
    let capturedOptions: { signal?: AbortSignal; onToken?: (token: string) => void } | undefined;
    ask.mockImplementation(
      (_q: string, _m: unknown, opts: { signal?: AbortSignal; onToken?: (token: string) => void }) => {
        capturedOptions = opts;
        return new Promise<Answer>(() => {});
      },
    );

    await submit('Streaming Frage');
    capturedOptions?.onToken?.('Teil 1 ');
    capturedOptions?.onToken?.('Teil 2');
    fixture.detectChanges();

    expect(el.querySelector('[data-testid="streaming-preview"]')?.textContent).toContain(
      'Teil 1 Teil 2',
    );
    const cancelBtn = el.querySelector('[data-testid="cancel-ask"]') as HTMLButtonElement;
    expect(cancelBtn).not.toBeNull();

    cancelBtn.click();
    await settle();
    expect(capturedOptions?.signal?.aborted).toBe(true);
  });

  it('discards the streamed preview when the stream reports model reasoning', async () => {
    let opts: { onToken?: (token: string) => void; onReset?: () => void } | undefined;
    ask.mockImplementation(
      (_q: string, _m: unknown, o: { onToken?: (token: string) => void; onReset?: () => void }) => {
        opts = o;
        return new Promise<Answer>(() => {});
      },
    );

    await submit('Frage');
    opts?.onToken?.('Let me analyze the question.');
    opts?.onReset?.();
    opts?.onToken?.('Antwort');
    fixture.detectChanges();

    const preview = el.querySelector('[data-testid="streaming-preview"]')?.textContent ?? '';
    expect(preview).toContain('Antwort');
    expect(preview).not.toContain('analyze');
  });

  it('saves the question as template and reloads the template list', async () => {
    const textarea = el.querySelector('textarea')!;
    textarea.value = 'Meine Frage';
    textarea.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === 'Als Vorlage speichern')!
      .click();
    fixture.detectChanges();

    const dialog = el.querySelector('[role="dialog"]')!;
    expect(dialog.querySelector('textarea')!.value).toBe('Meine Frage');
    const label = dialog.querySelector<HTMLInputElement>('[name="label"]')!;
    label.value = 'Test';
    label.dispatchEvent(new Event('input'));
    const loads = listPrompts.mock.calls.length;
    dialog.querySelector('form')!.dispatchEvent(new Event('submit'));
    await settle();

    expect(el.querySelector('[role="dialog"]')).toBeNull();
    expect(listPrompts.mock.calls.length).toBe(loads + 1);
  });

  it('does not ask while no answer model is available', async () => {
    answerBlocked.set(true);

    await submit('Frage');
    await settle();

    expect(ask).not.toHaveBeenCalled();
    expect(el.querySelector('button[type="submit"]')!.hasAttribute('disabled')).toBe(true);
    expect(el.textContent).toContain('Kein Antwort-Modell verfügbar');
  });

  it('describes provider errors specifically', () => {
    expect(
      describeError(new ApiError('openrouter: rate_limit (HTTP 429): slow down', 'rate_limit')),
    ).toBe(
      'Rate-Limit erreicht, bitte später erneut versuchen: openrouter: rate_limit (HTTP 429): slow down',
    );
    expect(
      describeError(new ApiError('claude: refusal: request declined (category: cyber)', 'refusal')),
    ).toContain('Anfrage vom Modell abgelehnt');
    expect(describeError(new Error('Backend ist nicht bereit.'))).toBe('Backend ist nicht bereit.');
  });
});
