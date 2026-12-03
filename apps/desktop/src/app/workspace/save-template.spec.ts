// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ApiClient, ApiError } from '../core/api-client.service';
import { nextId, SaveTemplate, templateId } from './save-template';

describe('SaveTemplate', () => {
  const addTemplate = vi.fn();
  let fixture: ComponentFixture<SaveTemplate>;
  let el: HTMLElement;
  let saved: number;

  beforeEach(() => {
    addTemplate.mockReset();
    saved = 0;
    TestBed.configureTestingModule({
      providers: [{ provide: ApiClient, useValue: { addTemplate } }],
    });
    fixture = TestBed.createComponent(SaveTemplate);
    fixture.componentRef.setInput('question', 'Was nutzt der Auth-Service?');
    fixture.componentInstance.saved.subscribe(() => saved++);
    fixture.detectChanges();
    el = fixture.nativeElement as HTMLElement;
  });

  const field = (name: string) => el.querySelector<HTMLInputElement>(`[name="${name}"]`)!;

  function type(name: string, value: string): void {
    field(name).value = value;
    field(name).dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }

  async function submit(): Promise<void> {
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('saves the question with a marked placeholder and the proposed id', async () => {
    addTemplate.mockResolvedValue({});
    type('label', 'Abhängigkeiten von …');
    field('template').setSelectionRange(14, 26);
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Platzhalter'))!
      .click();
    fixture.detectChanges();
    expect(el.querySelector('[data-testid="template-vars"]')?.textContent).toContain(
      'Auth_Service',
    );

    await submit();
    expect(addTemplate).toHaveBeenCalledWith({
      id: 'abhaengigkeiten-von',
      label: 'Abhängigkeiten von …',
      template: 'Was nutzt der {{Auth_Service}}?',
    });
    expect(saved).toBe(1);
  });

  it('offers a different id when the id is taken', async () => {
    addTemplate.mockRejectedValue(new ApiError('id already exists', undefined, 409));
    type('label', 'Vergleich');
    await submit();

    expect(saved).toBe(0);
    expect(field('id').value).toBe('vergleich-2');
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('vergleich-2');
  });

  it('does not save without a name', async () => {
    await submit();
    expect(addTemplate).not.toHaveBeenCalled();
  });

  it('proposes ids', () => {
    expect(templateId('Größe & Maß?')).toBe('groesse-mass');
    expect(nextId('a-2')).toBe('a-3');
  });
});
