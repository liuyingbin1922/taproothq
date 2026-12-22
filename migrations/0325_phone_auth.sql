-- Phone OTP codes are HMAC hashes, never raw codes. Network identifiers are hashed
-- before they reach auth_rate_limits. No phone number is added to users: the existing
-- user_identities mapping owns the sign-in identity.
CREATE TABLE IF NOT EXISTS public.phone_verifications (
    phone text PRIMARY KEY,
    code_hash text NOT NULL,
    expires_at timestamptz NOT NULL,
    attempts bigint NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_sent_at timestamptz NOT NULL,
    window_started_at timestamptz NOT NULL,
    send_count bigint NOT NULL DEFAULT 1 CHECK (send_count >= 0)
);

CREATE TABLE IF NOT EXISTS public.auth_rate_limits (
    key text PRIMARY KEY,
    count bigint NOT NULL DEFAULT 0 CHECK (count >= 0),
    expires_at timestamptz NOT NULL
);
