// Builds the Chrome Web Store upload ZIP: release assets WITH chrome.identity key
// omitted (`WXT_STORE=1`), renamed into .output/store/ so a directory of unpacked
// release zips never mixes it up with the self-hosted build.
import console from 'node:console';
import process from 'node:process';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const extDir = path.resolve(here, '..');
const pkg = JSON.parse(fs.readFileSync(path.join(extDir, 'package.json'), 'utf8'));

execFileSync('pnpm', ['exec', 'wxt', 'zip'], {
  cwd: extDir,
  stdio: 'inherit',
  env: { ...process.env, WXT_RELEASE: '1', WXT_STORE: '1' },
});

const outDir = path.join(extDir, '.output', 'store');
fs.mkdirSync(outDir, { recursive: true });
const from = path.join(extDir, '.output', `taproot-extension-${pkg.version}-chrome.zip`);
const to = path.join(outDir, `taproot-extension-${pkg.version}-chrome.zip`);
fs.renameSync(from, to);
console.log(`Store upload ZIP (no manifest key): ${path.relative(process.cwd(), to)}`);
