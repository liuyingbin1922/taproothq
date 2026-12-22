import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// A SOURCE-TEXT AUDIT, not a mounted-component test — web/ has no component-test
// infrastructure at all (see jobActionStrip.test.ts's own comment: no Svelte
// plugin, no DOM in vitest.config.ts).
//
// The account shell (/my/*) needs a footer, but not the marketing one: the four
// link columns and the popular-collections strip are noise next to an app surface
// with its own sidebar nav. `compact` keeps the bottom bar and drops the rest.
const SOURCE = readFileSync(join(import.meta.dirname, 'Footer.svelte'), 'utf8');

// The offset of the `{/if}` that closes the `{#if !compact}` block: before it is the
// marketing chrome the compact footer drops, after it the bottom bar every footer keeps.
const GUARD_END = SOURCE.indexOf('{/if}', SOURCE.indexOf('Popular collections'));

describe('Footer compact mode', () => {
  it('declares a compact prop defaulting to false', () => {
    expect(SOURCE).toMatch(/let\s*\{\s*compact\s*=\s*false\s*\}/);
  });

  it('skips the link groups and popular collections when compact', () => {
    const groupsAt = SOURCE.indexOf('{#each groups as group');
    const guardAt = SOURCE.lastIndexOf('{#if !compact}', groupsAt);
    expect(guardAt, 'expected an {#if !compact} guard before the link groups').toBeGreaterThan(-1);
    expect(GUARD_END).toBeGreaterThan(groupsAt);
  });

  it('still renders the bottom bar unconditionally', () => {
    const bottomBar = SOURCE.slice(GUARD_END);
    expect(bottomBar).toContain('©');
    expect(bottomBar).toContain('Cookie settings');
    expect(bottomBar).toContain('Every job, straight from the source.');
  });

  it('carries no upstream store, social or repository links', () => {
    for (const removed of [
      'productHunt',
      'stores as store',
      'APP_STORE_URL',
      'EXTENSION_STORE_URL',
      'EXTENSION_FIREFOX_URL',
      'SOCIAL_LINKS',
      'apps.apple.com',
      'chromewebstore.google.com',
      'addons.mozilla.org',
      'github.com',
    ]) {
      expect(SOURCE, `footer should not reference ${removed}`).not.toContain(removed);
    }
  });

  it("only borders the bottom bar's own top when compact (no divider from a section that isn't rendered)", () => {
    const commentAt = SOURCE.indexOf('Bottom bar:');
    const innerDivAt = SOURCE.indexOf('mx-auto flex max-w-6xl flex-col');
    const wrapperOpenTag = SOURCE.slice(commentAt, innerDivAt);
    expect(wrapperOpenTag).toContain('compact ?');
  });
});

describe('Footer navigation', () => {
  it('links Dictionary immediately after Skills glossary', () => {
    const skills = SOURCE.indexOf("label: 'Skills glossary'");
    const dictionary = SOURCE.indexOf("label: 'Dictionary'");
    const recruiters = SOURCE.indexOf("label: 'Recruiters'");
    expect(skills).toBeGreaterThan(-1);
    expect(dictionary).toBeGreaterThan(skills);
    expect(recruiters).toBeGreaterThan(dictionary);
    expect(SOURCE.slice(dictionary, recruiters)).toContain("resolve('/dictionary')");
  });
});
