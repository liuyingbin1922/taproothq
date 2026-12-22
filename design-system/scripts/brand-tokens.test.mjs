import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const light = JSON.parse(readFileSync(new URL('../tokens/color.tokens.json', import.meta.url), 'utf8'));
const dark = JSON.parse(readFileSync(new URL('../tokens/color-dark.tokens.json', import.meta.url), 'utf8'));

describe('forest brand tokens', () => {
  it('uses the requested forest anchor for primary actions', () => {
    expect(light.brand.$value).toBe('#255a41');
    expect(light.primary.$value).toBe('{brand}');
  });

  it('keeps the dark palette on the forest family', () => {
    expect(dark.brand.$value).toBe('#7FB394');
    expect(dark['brand-strong'].$value).toBe('#A9C4A6');
    expect(dark['brand-muted'].$value).toBe('#23362B');
    expect(dark['brand-ring'].$value).toBe('#4F7A62');
  });

  it('uses the warm paper and forest-ink neutrals', () => {
    expect(light.background.$value).toBe('#F4F1E7');
    expect(light.foreground.$value).toBe('#14241B');
    expect(light.card.$value).toBe('#FCFAF2');
    expect(light.secondary.$value).toBe('#EDE9DC');
    expect(light.muted.$value).toBe('#EFECDF');
    expect(light.accent.$value).toBe('#E3EDE2');
    expect(light.border.$value).toBe('#D6D3C5');
  });
});
