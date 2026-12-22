---
type: Reference
title: Application architecture
description: Find the module that owns a Taproot change.
generated:
  by: kimi
  at: 2026-11-30T14:10:36+00:00
sources:
  - resource: https://github.com/strelov1/freehire/blob/c0fc3518d5f25c66f39b069c943fe7a1fab840b9/AGENTS.md
  - resource: https://github.com/strelov1/freehire/blob/c0fc3518d5f25c66f39b069c943fe7a1fab840b9/internal/platform/AGENTS.md
  - resource: ../../internal/ai/assistant/AGENT-REFERENCE.md
  - resource: ../../internal/candidate/cv/AGENT-REFERENCE.md
  - resource: ../../internal/api/handler/feed.go
  - resource: ../../internal/platform/db/queries/feed_state.sql
  - resource: ../../internal/platform/db/queries/employer_analytics.sql
  - resource: ../../internal/application/viewlog/AGENTS.md
  - resource: ../../internal/platform/db/queries/user_profiles.sql
  - resource: ../../internal/identity/userprofile/userprofile.go
  - resource: ../../internal/identity/userprofile/preferences.go
  - resource: ../../internal/api/handler/preference_config.go
  - resource: ../../internal/api/handler/preference_match.go
  - resource: ../../migrations/0322_user_preference_config.sql
  - resource: ../../internal/api/handler/me_profile.go
  - resource: ../../web/src/lib/components/profile/PreferenceConfigCard.svelte
  - resource: ../../web/src/lib/api-methods/profile.ts
  - resource: ../../internal/api/handler/assistant_preference_config_tool.go
  - resource: ../../internal/engage/notify/match.go
  - resource: ../../internal/identity/userprofile/preferences_repository_integration_test.go
  - resource: ../../docs/agents/notifications/matching.md
  - resource: ../../internal/engage/bot/commands.go
  - resource: ../../internal/engage/feishunotify/client.go
  - resource: ../../internal/engage/feishunotify/notifier.go
  - resource: ../../internal/engage/notify/feishu_integration_test.go
  - resource: ../../internal/platform/db/queries/subscription_delivery.sql
  - resource: ../../web/src/lib/components/FeishuConnection.svelte
  - resource: ../../web/src/lib/components/filters/AlertChannels.svelte
  - resource: ../../internal/api/handler/feishu.go
  - resource: ../../internal/identity/auth/oauth/wechat.go
  - resource: ../../internal/identity/accounts/external_identity.go
  - resource: ../../internal/identity/accounts/external_identity_integration_test.go
  - resource: ../../migrations/0324_external_only_accounts.sql
  - resource: ../../web/src/lib/components/EmailVerificationBanner.svelte
  - resource: ../../internal/identity/phoneauth/service.go
  - resource: ../../internal/identity/phoneauth/smsbao.go
  - resource: ../../internal/identity/phoneauth/phoneauth_integration_test.go
  - resource: ../../internal/api/handler/phone_auth.go
  - resource: ../../internal/api/handler/phone_auth_integration_test.go
  - resource: ../../internal/platform/db/queries/phone_auth.sql
  - resource: ../../migrations/0325_phone_auth.sql
  - resource: ../../internal/engage/bot/jobs.go
  - resource: ../../internal/engage/bot/jobs_integration_test.go
  - resource: ../../web/src/lib/components/PhoneSignIn.svelte
  - resource: ../../web/src/lib/components/PhoneSignIn.spec.ts
  - resource: ../../../taproot-mobile/src/components/auth/PhoneAuthForm.tsx
  - resource: ../../../taproot-mobile/src/features/auth/session/sessionCoordinator.ts
---

Taproot aggregates IT jobs through a Go API and workers, with PostgreSQL,
Meilisearch and a SvelteKit web client. Start with the repository's
[architecture map](../architecture.md); use the current [module rules](../../AGENTS.md)
when that narrative and newer package instructions differ.

## Ownership

- HTTP routes and middleware: `internal/api`.
- Crawl adapters and intake: `internal/ingest`; follow the [catalogue flow](catalogue.md).
- Search index, drain and intent: `internal/search`.
- Posting identity, deduplication and wire shape: `internal/job`.
- CV and candidate evidence: `internal/candidate`.
- Enrichment, assistant and plan gates: `internal/ai`.
- Accounts and authentication: `internal/identity`.
- Tracking and mail: `internal/application`; notifications: `internal/engage`.
- Facet vocabulary: `internal/dict`; shared infrastructure: `internal/platform`.

These blocks form eight layers. Same-layer blocks cannot import each other;
read the target block's `AGENTS.md` before changing dependencies. The layer
mapping is enforced by depguard and `internal/platform/arch/layering`.

For deployment ownership, follow [operations](operations.md).

The Matches API resolves the caller's active source before querying the job index.
PostgreSQL stores the active choice separately from the per-source New watermark.
The API resolves saved searches by owner and leaves a deleted selection in place so
Matches can offer a return to profile matching.

The profile's companies to avoid have one writer: the owner-scoped
`POST /me/profile/excluded-companies` and `DELETE /me/profile/excluded-companies/:company_slug`
(`userprofile.Service.ExcludeCompany`/`UnexcludeCompany`). No profile save assigns the column,
so `PUT /me/profile` reports a legacy `excluded_companies` field as ignored and a stale
autosave cannot erase a hidden company. The append runs as one guarded upsert that holds the
row lock, checks the 200-entry bound and creates a minimal profile when none exists; a real
change advances `updated_at`, the filter version Matches cursors bind. The feed adds the full
list as a `company_slug NOT IN` group for both sources and both phases, outside the character
budget of the shared profile query.

Candidate preference scoring uses the optional `user_profiles.preference_config` JSONB
column. Its owner-scoped upsert assigns only that column, so changing weighted roles,
skills, locations, exclusions, search queries or thresholds cannot overwrite professional
profile fields or excluded companies. The identity service validates the config; candidate
`jobmatch.ScorePreferences` consumes the same type without an upward dependency. The local
migration is `0322_user_preference_config.sql`. The local contract exposes owner-scoped
GET/PUT `/me/preference-config`, and `GET /jobs/{slug}/match` adds the preference score beside
skill coverage. The Web profile explicitly saves the whole preference document through that API;
it does not reorder the job feed. MCP and general in-app chat expose `get_preference_config`
and a complete-document `replace_preference_config`; support, shortlist and other specialized
presets do not get the write. The write refuses omitted fields and uses the same validation
service. Saved-search notification matching applies an explicitly saved `digest_threshold` and
exclusions as a per-subscriber post-filter; NULL configs keep legacy behavior. The match response
also exposes `meets_minimum` from `min_score`, rendered as an explicit status on Web and mobile;
it does not filter or reorder a cursor feed. Production deployment is not asserted.

The optional Feishu/Lark webhook at `/api/v1/bot/feishu` requires app credentials and a
verification token. It handles URL verification and public `help`/`search`, latest-job `jobs` and
`job <slug>` detail commands through a platform-neutral plain-text command service. Job details use
jobs_read, reject private postings and bound description length. Account links live in `feishu_links` with unique
chat ownership; short-lived signed tokens use a Feishu-specific purpose. Linked chats may run
`save`, `hide` and `applied` through the existing jobtracking service. The client caches tenant
tokens, bounds requests and caps messages at 4000 runes. Saved-search subscriptions may deliver
over linked Feishu chats through the shared notification ledger; the plain-text notifier bounds
job listings without truncating overflow links. Delivery candidates, Agent channel admission and
backlog metrics read the live link. The Integrations card manages linking and saved-search channel
chips subscribe only linked chats. No external send is asserted.

WeChat Open Platform OAuth uses the shared state and session handlers with a provider-specific
appid/secret JSON exchange. Identity is unionid-first with openid fallback and no email. Its
external-only path creates a new passwordless account and binds the identity atomically; it never
looks up or joins by an empty email. Migration 0324 makes the email uniqueness index partial to
allow multiple such accounts. Web and mobile expose the enabled provider; accounts with no address
do not see an email-verification prompt. Real provider sign-in is not asserted.

Phone OTP lives in identity/phoneauth with an SMSBao transport. Codes are HMAC-hashed, expire in five
minutes, allow five failed attempts and are deleted on successful use. Atomic SQL enforces resend,
per-phone daily and hashed-network hourly limits. Phone identities use the external-only account
path without email. Public status/send/verify routes preserve the same-origin gate and shared session
cookie. Web and mobile hide phone sign-in when unavailable, use one autofill-friendly OTP input,
cancel WebOTP/timers on exit and preserve the 60-second resend countdown. Mobile verification goes
through SessionCoordinator's existing identity fencing and return-intent flow. Real SMS delivery is
not asserted.

Assistant merge consent is checked by the owner-scoped handler against the transcript;
requirement report normalization belongs to the CV store. Follow the current
[assistant contract](../../internal/ai/assistant/AGENT-REFERENCE.md) and
[CV report contract](../../internal/candidate/cv/AGENT-REFERENCE.md). These relative sources
describe the working checkout; they do not assert production deployment.

## Employer vacancy analytics

The private vacancy report scopes reads to the active company team. It combines
the [page-view rollup](../../internal/application/viewlog/AGENTS.md), Apply button
clicks from the public vacancy page, and delivered Taproot applications over
the same 30 completed UTC days. The [SQL queries](../../internal/platform/db/queries/employer_analytics.sql)
read daily unique page views and store only aggregate click counts.

## Employer application conversations

An active company team can mail the candidate and read replies in the
[application inbox](../../internal/ingest/directapply/AGENTS.md#candidate-conversations).
The shared [hosted mail worker](../agents/mail-stack.md#replies-to-employer-application-messages)
routes authenticated replies from the current candidate address to the delivered
application through an opaque Reply-To alias. PostgreSQL stores the conversation
and unread state independently of the hiring stage.
