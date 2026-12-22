import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const MARK = readFileSync(join(import.meta.dirname, 'BrandMark.svelte'), 'utf8');
const TOP_BAR = readFileSync(join(import.meta.dirname, 'TopBar.svelte'), 'utf8');

describe('brand identity color', () => {
  it('uses the semantic brand tone for the default mark', () => {
    expect(MARK).toContain("cls = 'size-5 shrink-0 text-brand-strong'");
  });

  it('carries the same tone through the top-bar wordmark', () => {
    expect(TOP_BAR).toMatch(/aria-label="taproot"\s+class="[^"]*text-brand-strong/);
  });
});
