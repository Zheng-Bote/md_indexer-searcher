// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, computed, inject } from '@angular/core';
import { HlmAlertImports } from '@spartan-ng/helm/alert';
import { HlmBadgeImports } from '@spartan-ng/helm/badge';
import { HlmSpinnerImports } from '@spartan-ng/helm/spinner';
import { BackendState } from '../core/backend.service';
import { WorkspaceService } from './workspace.service';

const LABELS: Record<BackendState, string> = {
  idle: 'Kein Vault',
  unindexed: 'Nicht indexiert',
  indexing: 'Indexiere Vault…',
  starting: 'Starte KI-Backend…',
  ready: 'Bereit',
  error: 'Fehler',
};

/** Status badge for the header. */
@Component({
  selector: 'app-backend-badge',
  imports: [HlmBadgeImports, HlmSpinnerImports],
  template: `
    <span
      hlmBadge
      role="status"
      [variant]="state() === 'error' ? 'destructive' : state() === 'ready' ? 'default' : 'secondary'"
    >
      @if (state() === 'indexing' || state() === 'starting') {
        <hlm-spinner class="size-3" aria-hidden="true" />
      }
      {{ label() }}
    </span>
  `,
})
export class BackendBadge {
  private readonly workspace = inject(WorkspaceService);

  protected readonly state = computed(() => this.workspace.status().state);
  protected readonly label = computed(() => LABELS[this.state()]);
}

/** Clickable header badge shown when a newer GitHub release is available. */
@Component({
  selector: 'app-update-badge',
  imports: [HlmBadgeImports],
  template: `
    @if (version(); as v) {
      @if (v.updateAvailable && v.latest && v.releaseUrl) {
        <button
          type="button"
          hlmBadge
          variant="outline"
          class="cursor-pointer hover:underline"
          [attr.aria-label]="'Neuere Version v' + v.latest + ' auf GitHub öffnen'"
          (click)="openRelease(v.releaseUrl)"
        >
          Neuere Version v{{ v.latest }} verfügbar
        </button>
      }
    }
  `,
})
export class UpdateBadge {
  private readonly workspace = inject(WorkspaceService);

  protected readonly version = this.workspace.version;

  protected openRelease(url: string): void {
    void this.workspace.openRelease(url);
  }
}

/** Explains the current backend state when questions are not possible yet. */
@Component({
  selector: 'app-backend-notice',
  imports: [HlmAlertImports],
  template: `
    @switch (status().state) {
      @case ('idle') {
        <div hlmAlert>
          <h2 hlmAlertTitle>Kein Vault ausgewählt</h2>
          <p hlmAlertDescription>
            Wähle links zuerst das gewünschte Modell und einen Vault-Ordner aus, und starte danach
            die Indexierung.
          </p>
        </div>
      }
      @case ('unindexed') {
        <div hlmAlert>
          <h2 hlmAlertTitle>Vault noch nicht indexiert</h2>
          <p hlmAlertDescription>
            Prüfe links das ausgewählte Antwort- und Embedding-Modell und klicke anschließend auf
            „Vault indexieren“, um den Index aufzubauen.
          </p>
        </div>
      }
      @case ('indexing') {
        <div hlmAlert>
          <h2 hlmAlertTitle>Vault wird indexiert</h2>
          <div hlmAlertDescription>
            <p>
              Beim ersten Mal kann das mit Embeddings auf CPU mehrere Minuten dauern. Danach sind nur
              geänderte Notizen betroffen.
            </p>
            @if (status().progress; as prog) {
              <div class="mt-3 flex flex-col gap-1.5" data-testid="indexing-progress">
                <div class="flex items-center justify-between text-xs font-medium">
                  <span>{{ prog.phase === 'embeddings' ? 'Embeddings werden berechnet' : 'Notizen werden gelesen' }}</span>
                  <span>{{ prog.done }} / {{ prog.total }} ({{ percent(prog.done, prog.total) }}%)</span>
                </div>
                <div
                  class="bg-secondary h-2 w-full overflow-hidden rounded-full"
                  role="progressbar"
                  [attr.aria-valuenow]="prog.done"
                  [attr.aria-valuemin]="0"
                  [attr.aria-valuemax]="prog.total"
                >
                  <div
                    class="bg-primary h-full transition-all duration-200"
                    [style.width.%]="percent(prog.done, prog.total)"
                  ></div>
                </div>
              </div>
            }
          </div>
        </div>
      }
      @case ('error') {
        <div hlmAlert variant="destructive" role="alert">
          <h2 hlmAlertTitle>Backend gestoppt</h2>
          <div hlmAlertDescription>
            <p>{{ status().message }}</p>
            @if (status().logTail.length > 0) {
              <details class="mt-2">
                <summary class="cursor-pointer">Protokoll</summary>
                <pre class="mt-1 max-h-48 overflow-auto text-xs whitespace-pre-wrap">{{
                  status().logTail.join('\n')
                }}</pre>
              </details>
            }
          </div>
        </div>
      }
    }
  `,
})
export class BackendNotice {
  protected readonly status = inject(WorkspaceService).status;

  protected percent(done: number, total: number): number {
    if (total <= 0) {
      return 0;
    }
    return Math.min(100, Math.round((done / total) * 100));
  }
}
