// Where the browser extension is installed from — shared by the landing's visible
// buttons (ExtensionLandingView.svelte) and the SoftwareApplication JSON-LD
// (routes/features/extension), so `installUrl` can never point somewhere the page
// does not offer. Same reason cliLinks.ts exists.
//
// Chrome Web Store and Firefox Add-ons URLs stay empty until this deployment
// publishes its own listings; until then we ship the CI-built release ZIP from
// our own GitHub Releases and document Load unpacked on the landing page.
export const EXTENSION_STORE_URL = '';
export const EXTENSION_FIREFOX_URL = '';

export const EXTENSION_RELEASES_URL = 'https://github.com/liuyingbin1922/taproothq/releases';
export const EXTENSION_CHROME_ZIP_URL =
  'https://github.com/liuyingbin1922/taproothq/releases/download/extension-v0.3.0/taproot-extension-0.3.0-chrome.zip';

/** What the panel does, in three lines — shared by the landing and homepage card. */
export const EXTENSION_CLAIMS = [
  'Reads the page itself',
  'Scores it against your CV',
  'Fills the application form',
] as const;
