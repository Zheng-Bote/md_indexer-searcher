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
      <!-- Folder name plus the full, wrapped path: vaults in the same parent folder stay distinguishable. -->
      <div
        class="rounded-md border px-2.5 py-1.5"
        role="group"
        aria-labelledby="vault-label"
        data-testid="vault-path"
      >
        @if (vault(); as path) {
          <p class="text-sm font-medium break-all">{{ vaultName() }}</p>
          <p class="text-muted-foreground text-xs break-all">{{ path }}</p>
        } @else {
          <p class="text-sm">Kein Vault ausgewählt</p>
        }
      </div>
      @if (stats(); as st) {
        <p class="text-muted-foreground text-xs" data-testid="vault-stats">
          {{ st.documents }} Notizen · {{ st.entities }} Entitäten
          @if (embeddingModel()) {
            · {{ st.embedded_sections }} / {{ st.sections }} Embeddings
          }
        </p>
        @if (missingEmbeddings()) {
          <p class="text-amber-600 dark:text-amber-400 text-xs" role="status">
            Fehlende Embeddings für {{ embeddingModel() }} – bitte „Neu indexieren“ klicken.
          </p>
        }
      }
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
  protected readonly vaultName = computed(() => folderName(this.vault() ?? ''));
  protected readonly embeddingModel = computed(() => this.workspace.settings().embeddingModel);
  protected readonly stats = this.workspace.stats;
  protected readonly missingEmbeddings = computed(() => {
    const st = this.stats();
    const emb = this.embeddingModel();
    return Boolean(emb && st && st.sections > 0 && st.embedded_sections < st.sections);
  });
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

/** Last segment of a folder path, ignoring trailing separators (POSIX and Windows). */
export function folderName(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '');
  return trimmed.split(/[\\/]/).pop() || trimmed || path;
}
