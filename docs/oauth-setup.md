# Third-party sign-in (Google, GitHub, LinkedIn)

OAuth sign-in is built in (`internal/identity/auth/oauth`). A provider is enabled when
both its client id and secret are set; until then `/api/v1/auth/oauth/providers` returns
an empty list and the sign-in page shows only email/password.

The callback URL is always:

```
https://taproothq.work/api/v1/auth/oauth/<provider>/callback
```

## Google

1. Open https://console.cloud.google.com/ → select (or create) a project.
2. **APIs & Services → OAuth consent screen**: choose *External*, fill app name, support
   email, developer contact. Scopes needed are the defaults `email` and `profile` (both
   non-sensitive, so no Google review is required). While the app is in *Testing* mode
   only accounts added under *Test users* can sign in; publish it (or keep test users)
   when ready.
3. **APIs & Services → Credentials → Create credentials → OAuth client ID**:
   - Application type: **Web application**
   - Authorized redirect URI: `https://taproothq.work/api/v1/auth/oauth/google/callback`
   - (Optional) Authorized JavaScript origin: `https://taproothq.work`
4. Copy the Client ID and Client Secret into `.env` on the server:

   ```bash
   OAUTH_GOOGLE_CLIENT_ID=...
   OAUTH_GOOGLE_CLIENT_SECRET=...
   ```

## GitHub

1. Open https://github.com/settings/developers → **OAuth Apps → New OAuth App**.
2. Fill in:
   - Application name: `taproot`
   - Homepage URL: `https://taproothq.work`
   - Authorization callback URL: `https://taproothq.work/api/v1/auth/oauth/github/callback`
3. Create the app, **Generate a new client secret**, and put both into `.env`:

   ```bash
   OAUTH_GITHUB_CLIENT_ID=...
   OAUTH_GITHUB_CLIENT_SECRET=...
   ```

## Optional: LinkedIn

1. https://www.linkedin.com/developers/ → Create app → Products → request *Sign In with
   LinkedIn* → Auth tab → Authorized redirect URLs:
   `https://taproothq.work/api/v1/auth/oauth/linkedin/callback`
2. `.env`: `OAUTH_LINKEDIN_CLIENT_ID`, `OAUTH_LINKEDIN_CLIENT_SECRET`.

## Enable and verify

Both the base `docker-compose.yml` and `deploy/docker-compose.prod.yml` pass
`OAUTH_*` from `.env` into the app container, so a restart is enough:

```bash
cd /srv/taproot
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d --force-recreate app
```

Verify:

```bash
curl -s https://taproothq.work/api/v1/auth/oauth/providers
# expected: {"data":["google","github"]}  (order per enabled providers)
```

Then open https://taproothq.work/signin — the provider buttons appear. A first sign-in
creates an account with a verified email (the provider's email is trusted); an account
that already exists with the same email is linked to the provider.

## Notes

- If the callback is refused with a redirect-URI mismatch, compare the URI byte for byte
  with the one registered — scheme, host, path, no trailing slash.
- The email/password path and OAuth accounts coexist; an OAuth-only account has no
  password, so the password form will not log it in.
- `OAUTH_WECHAT_*` and `OAUTH_APPLE_*` work the same way if you need regional or native
  sign-in later.
