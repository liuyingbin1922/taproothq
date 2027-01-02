# Publishing to the Chrome Web Store

Everything the dashboard asks for, kept next to the manifest it has to match.
Reviewers cross-check this copy against `extension/wxt.config.ts` and the code —
when one changes, change the other.

## Release checklist

1. **Bump the version** in `extension/package.json` (`version`). The store
   rejects a re-upload of a version it already has.
2. **Get the package** — run `cd extension && pnpm run zip:store` and upload
   `.output/store/taproot-extension-<version>-chrome.zip`. That build sets
   `WXT_STORE=1` so `manifest.json` has **no `key` field**, which Chrome Web Store
   rejects at upload time ("manifest must not contain key"). Do NOT upload the
   self-hosted zip from `pnpm run zip`: that one keeps the pinned dev key for
   unpacked installs (GitHub Releases) and also fails store upload.
3. **Upload** to the [Developer Dashboard](https://chrome.google.com/webstore/devconsole)
   (one-time $5 registration + a verified contact email).
4. Fill the listing, privacy practices, and permission justifications below.
5. Submit. Expect an in-depth manual review — `<all_urls>` guarantees it.
6. **After the item exists**, take its extension ID from the dashboard and add
   `<id>` to `EXTENSION_REDIRECT_ALLOWLIST` in `/srv/taproot/.env` on the production
   host (alongside the pinned dev ID `cbgopokinepahmdbapmkpjnfpbkojmjn`), then
   restart `app`.
   Current store item: `mjemjpgaaglikjmaojpphjhkoigiggcm` (publisher `5e9eda39-0a7b-4c32-86e5-e1be0f2ef091`); both it and dev ID `cbgopokinepahmdbapmkpjnfpbkojmjn` are in production `EXTENSION_REDIRECT_ALLOWLIST`. Until that lands, sign-in fails for everyone who installs from
   the store — the published build has no `key`, so its ID differs from the pinned dev one.

Still manual, not in the repo: the privacy-policy page (`https://taproothq.work/privacy`) and
1–5 screenshots at 1280×800 (side panel over a real job posting).

## Listing

**Name:** taproot

**Short description** (≤132 chars):

> Autofill long job-application forms in preview before writing, and get an AI job-search agent in Chrome's side panel.

**Single purpose** (the store requires exactly one):

> Assist the user with job applications on the page they are currently viewing.

**Detailed description:**

> taproot puts a job-application side panel next to whatever job page you are on.
>
> - Review before it fills: the Autofill tab lists every question on the application form with proposed answers from your profile and saved screening answers. Edit or uncheck any row, then fill the selected fields in one pass. taproot never clicks Submit.
> - Works on application forms across Greenhouse, Lever, Workday, Ashby, custom career sites and ATS iframes, including custom dropdown widgets matched strictly to their offered options.
> - Remembers your answers: new screening answers you confirm can be saved to your answer bank for the next form.
> - See how a posting matches your profile and ask the side-panel agent about the page you are reading.

You need a taproot account (`https://taproothq.work`). Sign in once from the panel; the extension does nothing until you do.

**Category:** Productivity. **Language:** English.

## Permission justifications

Paste one per field in the dashboard.

| Permission | Justification |
| --- | --- |
| `storage` | Stores the taproot session token issued by sign-in, plus the panel's last open conversation id. Local to the browser profile. |
| `tabs` | The panel needs the active tab's id and URL to know which page the user is asking about and to route read/fill requests to it. |
| `sidePanel` | The entire UI is a side panel opened from the toolbar icon. |
| `scripting` | Injects the form reader into the active tab's frames on demand, so Autofill can list the application's questions and write the answers the user confirmed. |
| `activeTab` | Scopes page access to the tab the user explicitly acted on from the panel. |
| `identity` | `launchWebAuthFlow` runs "Sign in with taproot" and returns the session token to the extension. Not used for Google account data. |
| `downloads` | Used only by "Attach tailored CV" to save the user's own tailored CV PDF from their taproot account to a temporary local file path so it can be placed into the page's resume upload control. |
| `debugger` | Used only when the user clicks "Attach tailored CV": DOM.setFileInputFiles is the only way to put a PDF into an HTML file input, since page scripts and content scripts cannot set input.files. Detaches immediately after attaching. Never inspects network traffic or reads page data through the debugger. |
| `host_permissions: <all_urls>` | Applications live on arbitrary hosts — Greenhouse, Lever, Workday, Ashby, and thousands of company career pages and ATS iframes. The user decides which page to fill, so the host set cannot be enumerated in advance. Form fields are read into the panel's preview only while the side panel is open and the user is on that tab; nothing is written unless the user clicks Fill. |

## Privacy practices

Data collected — declare all four:

- **Personally identifiable information** — name, email, phone and CV fields from
  the user's taproot profile, fetched to fill application forms.
- **Authentication information** — the taproot session JWT, kept in
  `chrome.storage.local`.
- **Website content** — the URL, title and visible text (capped at 5000
  characters, see `extension/lib/scraper.ts`) of the page open while the user is
  asking about it, plus the form fields Autofill reads. Sent to `taproot.me`
  and nowhere else.

  Two things worth stating plainly, because they changed: the agent now decides
  when to read the page — during a turn, when the user's question is about what is
  in front of them — rather than the user pressing a button to hand it over. And a
  page read this way is kept in that conversation's transcript, which the user can
  read and delete from their taproot account.

  Reads are bounded and visible. Only ordinary web pages are read: a browser
  settings page, another extension's page, or a local file is refused before it is
  touched. And every read is named in the conversation itself — the panel shows
  which page it read, without the query string, so a read the user did not expect
  is one they can see.

- **User activity** — anonymous usage events (`extension/lib/analytics.ts`):
  the panel opened, a sign-in, a chat message sent, Autofill run, a plan limit
  shown and its upgrade link clicked. Sent to Google Analytics under a random
  per-install id, never the taproot account; no URL, page text, message or
  profile field is ever part of an event. This is the only request the
  extension makes to a host other than `taproot.me`.

Not collected: health, financial, location, personal communications, browsing
history, keystroke logging.

Certifications to tick: data is not sold to third parties, not used or
transferred for purposes unrelated to the extension's single purpose, and not
used for creditworthiness or lending.

The Privacy practices tab's **Single purpose description** field must carry the
exact same string as Store listing's **Single purpose**:
`Assist the user with job applications on the page they are currently viewing.`

Contact email is an **account-level** setting (left-hand dashboard **Settings**,
not the item's tabs): add the publisher contact email, click **Verify email address**,
follow the link in the verification email, then return to **Privacy practices** and
click **Save draft**. Data-collection checkboxes to tick: Personally identifiable
information (name, email), Authentication information, and Website content — leave
all other data types unchecked, and tick all three certifications.

The privacy policy at the URL you enter must say the same thing and state
compliance with the Chrome Web Store limited-use requirements. It has to be
reachable over HTTPS without a login — the review bot crawls it.

## Automated publishing (after the first manual release)

The Chrome Web Store API only updates an **existing** item — it cannot create the
first listing, so everything above stays a one-time manual pass. Once that first
release is live, `.github/workflows/extension.yml` uploads and submits every
subsequent version bump automatically (gated on the GitHub Release step actually
having created a new tag, so an unchanged version is never re-uploaded — the
store rejects that anyway).

It's a no-op until three secrets exist on the repo. One-time setup:

1. [Google Cloud Console](https://console.cloud.google.com/) → new (or existing)
   project → **APIs & Services → Library** → enable the **Chrome Web Store API**.
2. **APIs & Services → Credentials** → **Create credentials → OAuth client ID**
   → Application type **Desktop app** — NOT "Chrome Extension": that type has no
   client secret and cannot mint a refresh token. Download the JSON from the
   creation dialog; it is the only place the secret is shown in full.
3. Get a refresh token once, from a machine with a browser (this is the only
   interactive step). `chrome-webstore-upload-cli@3` no longer has a
   `refresh-token` command — run without one it exits 0 and prints nothing — so
   use the installed-app OAuth flow directly: open
   `https://accounts.google.com/o/oauth2/v2/auth` with the client id, a
   `http://127.0.0.1:<port>` redirect, `response_type=code`,
   `scope=https://www.googleapis.com/auth/chromewebstore`, `access_type=offline`
   and `prompt=consent`; sign in with the **same Google account that owns the
   Developer Dashboard item**; exchange the returned code at
   `https://oauth2.googleapis.com/token` (`grant_type=authorization_code`) and
   keep the `refresh_token` from the response. A refresh token stops working
   when it is revoked or the account's password changes, and the publish step
   then fails with `invalid_grant` — mint a new one the same way.
4. Add three repo secrets (Settings → Secrets and variables → Actions):
   `CHROME_WEBSTORE_CLIENT_ID`, `CHROME_WEBSTORE_CLIENT_SECRET`,
   `CHROME_WEBSTORE_REFRESH_TOKEN`.

`CHROME_WEBSTORE_EXTENSION_ID` is not a secret — it's hardcoded in the workflow
as the published item's id (`ijfaechijopdlikalojadpojmpilplnj`, from the
dashboard URL), which is **not** the same id `wxt.config.ts`'s pinned dev key
produces locally.

The store refuses to PUBLISH (the upload still lands as a draft) until the
item's **Privacy practices** tab in the dashboard is filled in — the publish
step fails with `Publish condition not met`. The answers are in the Privacy
practices section above.

Re-running a failed publish job does nothing on its own: the store step is
gated on the GitHub Release being newly created, and the re-run finds it
already there. Delete the release (`gh release delete extension-v<version>
--yes --cleanup-tag`) before re-running.

Submitting a build this way still enters Google's normal manual review queue —
`<all_urls>` guarantees that regardless of who uploads it. Automation removes
the manual dashboard upload step, not the wait.
