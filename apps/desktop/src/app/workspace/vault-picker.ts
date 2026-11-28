// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, computed, inject } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { toast } from '@spartan-ng/brain/sonner';
import { open } from '@tauri-apps/plugin-dialog';
import { WorkspaceService } from './workspace.service';

@Component({
  selector: 'app-vault-picker',
  imports: [HlmButtonImports],
  template: `
    <div class="flex flex-col gap-1.5">
      <span class="text-sm font-medium" id="vault-label">Vault</span>
      <p
        class="truncate rounded-md border px-2.5 py-1.5 text-sm"
        aria-labelledby="vault-label"
        [title]="vault() ?? ''"
      >
        {{ vault() ?? 'Kein Vault ausgewählt' }}
      </p>
      <div class="flex flex-col gap-2">
        <button hlmBtn variant="outline" type="button" [disabled]="busy()" (click)="pick()">
          Vault auswählen…
        </button>
        @if (vault()) {
          <button
            hlmBtn
            [variant]="unindexed() ? 'default' : 'outline'"
            type="button"
            [disabled]="busy()"
            (click)="index()"
          >
            {{ unindexed() ? 'Vault indexieren' : 'Neu indexieren' }}
          </button>
        }
      </div>
    </div>
  `,
})
export class VaultPicker {
  private readonly workspace = inject(WorkspaceService);

  protected readonly vault = computed(() => this.workspace.settings().vault);
  protected readonly unindexed = this.workspace.unindexed;
  protected readonly busy = computed(() => {
    const state = this.workspace.status().state;
    return state === 'indexing' || state === 'starting';
  });

  protected async pick(): Promise<void> {
    const selected = await open({ directory: true, multiple: false, title: 'Vault auswählen' });
    if (typeof selected !== 'string') {
      return;
    }
    try {
      await this.workspace.selectVault(selected);
    } catch (err) {
      toast.error('Vault konnte nicht geöffnet werden', { description: String(err) });
    }
  }

  protected async index(): Promise<void> {
    try {
      await this.workspace.indexVault();
    } catch (err) {
      toast.error('Indexierung fehlgeschlagen', { description: String(err) });
    }
  }
}
