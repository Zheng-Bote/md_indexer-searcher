// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Component, DOCUMENT, inject, OnInit } from '@angular/core';
import { toast } from '@spartan-ng/brain/sonner';
import { HlmToasterImports } from '@spartan-ng/helm/sonner';
import { AskPanel } from './workspace/ask-panel';
import { BackendBadge, BackendNotice, UpdateBadge } from './workspace/backend-status';
import { GapReportPanel } from './workspace/gap-report-panel';
import { ModelSelector } from './workspace/model-selector';
import { SearchPanel } from './workspace/search-panel';
import { VaultPicker } from './workspace/vault-picker';
import { WorkspaceService } from './workspace/workspace.service';

@Component({
  selector: 'app-root',
  imports: [AskPanel, BackendBadge, BackendNotice, GapReportPanel, HlmToasterImports, ModelSelector, SearchPanel, UpdateBadge, VaultPicker],
  template: `
    <div class="flex h-dvh flex-col">
      <header class="flex items-center justify-between border-b px-4 py-3">
        <div class="flex items-baseline gap-2">
          <h1 class="text-base font-semibold">md-indexer</h1>
          @if (version(); as v) {
            <span class="text-muted-foreground text-xs" aria-label="Aktuelle Version">v{{ v.current }}</span>
          }
        </div>
        <div class="flex items-center gap-2">
          <app-update-badge />
          <app-backend-badge />
        </div>
      </header>
      <div class="flex min-h-0 flex-1">
        <aside class="flex w-72 shrink-0 flex-col gap-6 overflow-y-auto border-r p-4" aria-label="Einstellungen">
          <app-vault-picker />
          <app-model-selector />
        </aside>
        <main class="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
          <app-backend-notice />
          <app-search-panel />
          <app-gap-report-panel />
          <app-ask-panel />
        </main>
      </div>
    </div>
    <hlm-toaster />
  `,
})
export class App implements OnInit {
  private readonly workspace = inject(WorkspaceService);
  protected readonly version = this.workspace.version;

  constructor() {
    // Follow the OS color scheme; Spartan's dark tokens are keyed on the .dark class.
    const root = inject(DOCUMENT).documentElement;
    const media = matchMedia('(prefers-color-scheme: dark)');
    const apply = () => root.classList.toggle('dark', media.matches);
    apply();
    media.addEventListener('change', apply);
  }

  ngOnInit(): void {
    this.workspace
      .init()
      .catch((err: unknown) => toast.error('Start fehlgeschlagen', { description: String(err) }));
  }
}
