# Knowledge update history

## 2026-12-06

Rebranded the fork as Taproot. The new mark is an upward arrow rising from a taproot,
generated as a single-colour SVG and rendered into the Web favicon/apple-touch/email
assets, the mobile icon/splash set, and the extension icon set. The Web shell (header,
drawer, auth panel, footer), Open Graph cards, email chrome, bot help text, mobile
config, and extension manifest now use the Taproot name, `taproot.jobs` domain, and
"Every job, straight from the source." tagline.

Removed upstream-only footer content: the Product Hunt and Datacircle badges, the App
Store/Chrome/Firefox buttons, the upstream social row, and the upstream repository link.
Store, repository, and social URLs are now empty constants that the affected components
hide until this deployment has its own listings. The upstream MCP directory entries were
removed for the same reason.

Kept two compatibility identifiers whose rename would break stored data: the Go module
path `github.com/strelov1/freehire`, and Stripe's `freehire_user_id` metadata key on
existing subscriptions. Changed the values that are part of the served contract: the
apply provider key and direct-apply prefix, Prometheus metric names, MCP server
identity/headers, widget URIs, the WebSocket subprotocol marker, and the mobile OAuth
callback scheme. Scheduler paths, worker textfile names, Redis namespaces and log
sources now default to Taproot; hosts must apply matching directory/user names or set
the environment overrides. Added `NOTICE` with the upstream MIT attribution; `LICENSE`
retains the original copyright. Deployment, store listings, Apple team, logo proxy and
email domain configuration remain host work and are not asserted here.

Replaced the inherited FreeHire visual language with the Taproot "Field Guide" system:
warm paper canvas, forest ink, Fraunces display type, IBM Plex Mono metadata, sage/clay/
gold accents, 2px tags, 6px controls and hairline rules. The design tokens and primitives
were restyled first, then the shell, homepage hero, job feed, filters, job detail, company
header, tracker, account rail, sign-in and the extension/mobile job cards. Job results are
now ledger rows with serif titles, mono provenance, square skill tags and a compact
`fit %` strip instead of stacked rounded cards; the homepage uses an editorial display
hero and numbered, rule-separated sections. The logo proxy is disabled until this
deployment runs one, so company/source marks render as sage monogram stamps instead of
broken images. Existing API, data, routes, analytics and component props are unchanged;
Web tests, build, type check, design-system tests and token coverage are the evidence.
Finished the long-tail pass: every page h1 now uses the display face, contrast tokens were
tightened (muted ink, clay and warning text), the sign-in brand panel's headline returned to
the brand foreground, and source provenance no longer uses a translucent muted tone. The
Playwright axe suite now passes all 27 checks across home, jobs, job detail, company,
pricing and sign-in, including 390px overflow and 44px touch targets. Dark-mode screenshots
of the same routes were inspected. Size-limit budgets still pass on every route. No
functional behavior changed.

## 2026-12-01

Added `scripts/xhs-draft.mjs`, a local Xiaohongshu (RED) post drafter for the migrated
personal workflow. It reads the public `GET /api/v1/jobs?limit` envelope, renders a
Chinese-language draft with each job's source and public `/jobs/{slug}` link, and writes
`data/xhs-draft.md`. It never publishes and never calls a model. It deliberately has no
score threshold: the public list returns newest-first rows, not a "qualified" subset, so
the draft reports how many rows it received rather than claiming a pass rate. Unit tests
use an injected fetch; a local stub server exercised the CLI end to end. No production
API or Xiaohongshu publish is asserted.

Added WeChat Open Platform OAuth with appid/secret token exchange, unionid-first identity and
openid fallback. WeChat has no verified email, so a dedicated transaction creates only a new
passwordless external-only account; no empty-email lookup or account join exists. Migration 0324
keeps non-empty addresses unique while allowing multiple external-only accounts. Web and mobile
label the provider, and the email-verification banner hides when no address exists. Offline protocol
tests and real-Postgres identity tests are the evidence; no real WeChat sign-in is asserted.

Added server-side phone OTP through phoneauth and SMSBao. HMAC-hashed codes expire in five minutes,
allow five failed attempts and are single-use. Atomic Postgres statements enforce a 60-second resend
interval, four sends per phone per day and twenty per hashed network identifier per hour. Phone
identities reuse the external-only account path without email. Public status/send/verify routes use
the existing same-origin and session transport. Tests cover lifecycle, limits and HTTP cookie issue;
no real SMS is asserted.

Web and mobile now expose phone sign-in only when configured. Both use one OTP input with native
autofill metadata; Web has an abortable WebOTP listener and both cancel timers/listeners on teardown.
The mobile flow uses SessionCoordinator's existing fencing and return-intent path and preserves the
60-second resend countdown. Component, API and session tests are the evidence; no real SMS is asserted.

Extended the platform-neutral bot with `jobs` and `job <slug>`. Lists use the existing public search;
details read jobs_read and reject private postings, with bounded descriptions and existing salary
formatting. Feishu uses the same service and linked-account write commands. Unit and real-Postgres
coverage are the evidence.


Verified the local Docker stack on ARM64 after making the pinned Typst download architecture-aware.
The preference repository's real-Postgres round trip now covers first-write NOT NULL constraints
and preservation of an existing professional profile. The Compose Web origin defaults to the
public Web container origin, so session-issuing browser requests pass the existing origin gate.

Added an optional Feishu/Lark webhook with token verification, URL verification and public
read-only `help`/`search` commands. The Feishu client covers token caching, refresh, timeout and
Unicode-safe truncation. Account linking now uses short-lived purpose-separated tokens and a
unique user/chat table. Linked chats can save, hide or mark jobs applied through the existing
jobtracking service. Saved-search delivery now resolves linked Feishu chats through the same
ledger, schedules and backlog metrics as other channels. Plain-text digest rendering reserves its
overflow links inside the 4000-rune limit. The Integrations UI issues link tokens, copies the bot
command, rechecks and disconnects; saved-search controls subscribe only linked chats. Real Postgres
tests cover linked delivery and unlinked soft-skips. No external Feishu send or production rollout
is asserted.

## 2026-11-30

Documented the optional candidate preference config stored on `user_profiles` and the
preference-scoring boundary shared by identity and candidate. Evidence is the local
validation service, migration, SQL queries and focused Go tests. The local contract exposes
GET/PUT `/me/preference-config`, and the job-match response carries the preference score. The
Web profile now loads and explicitly saves the complete config through the shared API client;
component tests cover loading, editing, validation, failure and retry. The mobile editor uses
the same API. MCP and general in-app chat now expose a dedicated read plus a validated
complete-document replace; partial replacements are refused, and specialized presets keep
their existing tool boundaries. Saved-search notifications now apply an explicitly saved
preference digest threshold and exclusions after the shared search; accounts without a config
keep their previous behavior. `min_score` now drives a `meets_minimum` indicator in the match
response and its Web/mobile presentation, not a cursor-feed filter. No feed reordering or
production deployment is asserted.

## 2026-11-23

Documented unresolved LinkedIn ATS journal events and the provenance of their
destination and career hostnames. Evidence is the ingest worker and resolver tests.

## 2026-11-22

Recorded Jobs.ac.uk and CharityJob source identity, listing coverage and detail hydration.
The provider notes cite crawler observations and captured-response regression tests.

Documented LinkedIn "firehose" searches: Board `*` omits the `keywords` parameter so one search
per location lists the whole market, and `tenants.jobage_hours` (1..720, overrides `jobage`)
sets sub-day windows. Evidence is a live guest-API measurement: keyword-less
`location=Germany&f_TPR=r86400&f_AL=true` returns cards, and listing depth tops out around
600-700 cards per query (start=700 empty for Germany, and once for the US, whose 24h Easy Apply
flow exceeds it), so big markets need windows of a few hours. `harvest-linkedin` gained
`--jobage-hours` and a per-entry `jobage_hours`. No production rollout is asserted.

## Additional job boards — 2026-11-22

Added crawl-host measurements and captured-response tests for Jobs.cz, ClearanceJobs,
Naukrigulf, Dribbble, Awwwards, Canada's Job Bank, CV-Online and CVbankas. The provider
notes record catalogue coverage, request rates, and cases where the source exposes
only a bounded listing or a partner redirect. The generated source catalogue and
display labels come from the local registration. Production runs are verified separately.

## 2026-11-17

Documented the optional LinkedIn Easy Apply listing pass (`tenants.easyapply_pages`). Evidence is a
live guest-API measurement today: 6 of 6 Easy Apply cards had an on-site apply control against 1 of
8 without the filter; the detail page still decides publication. No production rollout is asserted.

Documented the LinkedIn non-native read cache (`linkedin_postings_read`): external and unknown
postings are re-read only after the body-refresh window. Evidence is the implementation and its
tests; no production rollout is asserted.

Documented that the LinkedIn adapter re-reads a stored posting only every `BODY_REFRESH_DAYS`
through the seen-set (provider-wide, keyed by bare posting id), and that a liveness touch never
reopens a `native_source_pending` row. Evidence is the implementation and its tests; the
`ingest-env/linkedin.env` setting is applied separately.

## 2026-11-16

Documented independent WantApply global/Cyprus inventories and the original-postings
exception to company-wide coverage. Evidence is the adapter, coverage implementation,
and regression tests; production recovery is checked separately.

Linked assistant merge consent and requirement-report ownership to their current package
references. Evidence is the local working tree and regression tests, not a production rollout.

Documented native ATS ownership for external LinkedIn discoveries, identity-preserving
transfer, board discovery and scheduler ownership. Evidence is the implementation and
public Gist HRsmart sample; deployment is verified separately.

## 2026-11-15

Linked the catalogue concept to the WhatJobs summary-matching implementation and
its worker reference. Evidence is the local source and captured public postings;
no production deployment is asserted.

## 2026-11-14

Created the OKF v0.2 navigation bundle from repository instructions and package
references. Concepts include pinned source provenance and agent authorship;
production state and human verification have not been asserted.

## LinkedIn source identity and related discovery — 2026-11-16

Recorded numeric posting identity with legacy id/history preservation, the closed-history
URL lookup index, and bounded first-level related-job discovery. Configured Scrapling
routing retains the source's request budget. This describes the checkout implementation;
production rollout is verified separately.

## Recurring LinkedIn harvest — 2026-11-16

Added provenance for registering the existing hiring-market worklist into the normal
board catalogue and for bounded per-search page/date options. Runtime yield is measured
separately; the worklist is not evidence of complete LinkedIn coverage.

## Concurrent LinkedIn posting writes — 2026-11-16

Recorded the transaction-scoped gate for each native LinkedIn posting before legacy identity
lookup and writes. A production-candidate integration run exposed a competing public-slug
unique check before the ordinary upsert conflict branch. This is a write correctness rule;
provider request pacing and unrelated posting writes keep their existing behavior.

## LinkedIn intake and related discovery — 2026-11-16

Updated catalogue provenance for shared LinkedIn link intake, contributor attribution,
numeric posting identity with legacy-row preservation, and bounded first-level related
job discovery. Configured API fetch routing changes only LinkedIn; arbitrary ATS URL
resolvers keep their guarded transport. This describes the checkout implementation, not a
production rollout.

Verified native intake preserves regional board identity and contributor attribution on
vanity posting hosts. A recorded board adopts its provider even when the exact posting
read fails, while operator pauses remain intact. Evidence is the focused handler
integration suite; production verification is separate.

Preserved independently verified native employer metadata across a later posting-read
failure. The regression covers pending-board naming and a successful native retry with
an adapter that labels jobs from its board entry; no unverified posting is published.

## LinkedIn throttle retries — 2026-11-17

The first 80-search harvest run (2026-11-17) logged ten detail 429s in 25 minutes through the
Scrapling proxy; each ended its search after 7-64 of ~100 listed postings while neighbouring
requests were served. The adapter now retries a 429 twice after growing pauses before treating
it as a refusal. 403/999 and a persistent 429 still stop the board; pacing is unchanged.

## Vendor hosts from LinkedIn employer discovery — 2026-11-17

The first 80-search LinkedIn harvest onboarded three vendor addresses as employer boards from
career-page links: iCIMS's cookie-script host, Recruitee's analytics and careers_not_hosted
fallback hosts, and SmartRecruiters' candidate portal path. Each was probed (404, empty, redirect,
0 postings); the recognizer now reserves them. qa.recruitee.com is a live tenant and stays.

## LinkedIn request interval — 2026-11-17

The LinkedIn limiter's 2s spacing became `LINKEDIN_REQUEST_INTERVAL` (default unchanged,
100ms..10s, invalid fails the crawl). Requests already leave through the rotating proxy with a
new exit IP each, and 158 searches after the 429 retry met no refusal at 2s, so the per-process
spacing, not LinkedIn, was the throughput bound. Ops lowers it in steps.

## HelloWork liveness backstop — 2026-11-22

Recorded the status-only backstop and its worker ownership in
[operations](operations.md#application-evidence).

## Streamed posting liveness — 2026-11-22

Recorded the identity-only refresh for unreadable eFinancialCareers listings and the
shared ingest stream. Source coverage counts listed identities. The pipeline keeps their
unreadable tally and refreshes existing open rows without rewriting posting content. When
stream coverage is unproven it withholds every identified employer from the company sweep.

## Korean and Vietnamese title dictionaries — 2026-11-22

Recorded the title dictionary and role picker alias generator in the
[catalogue concept](catalogue.md#title-classification).

Vietnamese role categories now reach CV matching through rendered text. Scorer regressions
cover exact titles, equivalent roles and multiple roles on one rendered line. Korean course
and Vietnamese teaching and recruiting titles retain their exclusions from technical-job search.

## LinkedIn firehose skips recommendations — 2026-11-22

In the first firehose hour detail reads were 83% of LinkedIn requests. A keyword-less search
already lists the whole market newest first, so the related-jobs companion (one full page plus
up to 20 recommendation detail reads per search) only added older postings. Firehose searches
skip it; keyword searches keep it.

## Employer vacancy analytics — 2026-11-23

Recorded the [report sources and company scope](architecture.md#employer-vacancy-analytics).
The report uses the existing page-view rollup and stores only aggregate Apply clicks.

## Employer application conversations — 2026-11-23

Recorded the [team-scoped conversation](architecture.md#employer-application-conversations)
and the hosted mail reply path.

## Weekly hiring-demand comparison — 2026-11-23

Recorded the [publication-date rollup and comparison window](../agents/public-figures.md#weekly-hiring-demand).

## Sign-in exception correlation — 2026-11-23

Linked the [sign-in telemetry flow](../error-telemetry.md#sign-in-exceptions-and-session-recovery)
from operations ownership. The browser emits the incident and session outcome,
and the production Vector receiver normalizes both.
