// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ApiClient, ApiError } from '../core/api-client.service';
import { ModelInfo } from '../core/api.types';
import { BackendStatus } from '../core/backend.service';
import { AppSettings } from '../core/settings.service';
import { ModelSelector } from './model-selector';
import { WorkspaceService } from './workspace.service';

describe('ModelSelector', () => {
  let testModel: ReturnType<typeof vi.fn>;
  let refreshModels: ReturnType<typeof vi.fn>;
  let settings: ReturnType<typeof signal<AppSettings>>;

  beforeEach(() => {
    globalThis.ResizeObserver ??= class {
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
    };
    testModel = vi.fn();
    refreshModels = vi.fn().mockResolvedValue(undefined);
    settings = signal<AppSettings>({
      vault: '/vault',
      answerModel: { provider: 'ollama', name: 'qwen3:14b' },
      embeddingModel: 'bge-m3',
      envFile: null,
    });

    TestBed.configureTestingModule({
      providers: [
        { provide: ApiClient, useValue: { testModel } },
        {
          provide: WorkspaceService,
          useValue: {
            settings,
            models: signal<ModelInfo[]>([
              { name: 'qwen3:14b', size: 1, provider: 'ollama', locality: 'local', kind: 'generation' },
            ]),
            status: signal<BackendStatus>({
              state: 'ready',
              vault: '/vault',
              apiBaseUrl: 'http://127.0.0.1:1',
              message: null,
              logTail: [],
            }),
            ready: signal(true),
            canListModels: signal(true),
            contextBudget: signal({ tokens: 7000, source: 'auto' }),
            systemInfo: signal({ totalMemoryGb: 32, cpuCores: 8, arch: 'aarch64', os: 'macos' }),
            refreshing: signal(false),
            answerNotice: signal(null),
            embeddingNotice: signal(null),
            localError: signal(null),
            modelsError: signal(null),
            refreshModels,
            selectAnswerModel: vi.fn().mockResolvedValue(undefined),
            selectEmbeddingModel: vi.fn().mockResolvedValue(undefined),
            selectEnvFile: vi.fn().mockResolvedValue(undefined),
          },
        },
      ],
    });
  });

  it('shows the context budget of the selected answer model', () => {
    const fixture = TestBed.createComponent(ModelSelector);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('[data-testid="context-budget"]')?.textContent?.trim()).toBe(
      'Kontext-Budget: 7.000 Tokens (automatisch für dieses System)',
    );
  });

  it('tests the selected answer model and displays latency in ms', async () => {
    testModel.mockResolvedValue({
      model: 'qwen3:14b',
      provider: 'ollama',
      locality: 'local',
      duration_ms: 123,
    });
    const fixture = TestBed.createComponent(ModelSelector);
    const el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();

    const btn = el.querySelector('[data-testid="test-answer-model"]') as HTMLButtonElement;
    btn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(testModel).toHaveBeenCalledWith({ provider: 'ollama', name: 'qwen3:14b' });
    expect(el.textContent).toContain('OK (123 ms)');
    expect(refreshModels).toHaveBeenCalledTimes(1);
  });

  it('displays a classified error message when the model test fails', async () => {
    testModel.mockRejectedValue(
      new ApiError('claude: auth (HTTP 401): invalid api key', 'auth'),
    );
    const fixture = TestBed.createComponent(ModelSelector);
    const el = fixture.nativeElement as HTMLElement;
    fixture.detectChanges();

    const btn = el.querySelector('[data-testid="test-answer-model"]') as HTMLButtonElement;
    btn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el.textContent).toContain('API-Key ungültig oder ohne Berechtigung');
  });
});
