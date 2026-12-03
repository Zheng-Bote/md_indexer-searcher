// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

import { Service } from '@angular/core';

export type DiagramTheme = 'default' | 'dark';

/** Image of a diagram; the size lets the page reserve its space before it is loaded. */
export interface Diagram {
  src: string;
  width: number;
  height: number;
}

/** Draws Mermaid code as an SVG image. Mermaid is loaded with the first diagram. */
@Service()
export class MermaidRenderer {
  /** Mermaid's theme is global, so diagrams are drawn one after the other. */
  private queue: Promise<unknown> = Promise.resolve();
  private count = 0;

  /** Rejects if `code` is not a valid diagram. */
  render(code: string, theme: DiagramTheme): Promise<Diagram> {
    const result = this.queue.then(() => this.draw(code, theme));
    this.queue = result.catch(() => undefined);
    return result;
  }

  private async draw(code: string, theme: DiagramTheme): Promise<Diagram> {
    const { default: mermaid } = await import('mermaid');
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'strict',
      suppressErrorRendering: true,
      theme,
    });
    const { svg } = await mermaid.render(`mermaid-${++this.count}`, code);
    return svgImage(svg);
  }
}

/** Converts SVG markup to a data URL for <img>, with its natural size taken from the viewBox. */
export function svgImage(markup: string): Diagram {
  const svg = new DOMParser().parseFromString(markup, 'text/html').querySelector('svg');
  if (!svg) {
    throw new Error('Kein Diagramm erzeugt');
  }
  const [, , width, height] = (svg.getAttribute('viewBox') ?? '')
    .split(/[\s,]+/)
    .map((n) => Math.ceil(Number(n)));
  if (!width || !height) {
    throw new Error('Leeres Diagramm');
  }
  svg.setAttribute('width', String(width));
  svg.setAttribute('height', String(height));
  const xml = new XMLSerializer().serializeToString(svg);
  return { src: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(xml)}`, width, height };
}
