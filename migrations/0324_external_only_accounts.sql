-- migrate: no-transaction
-- External-only accounts (initially WeChat) carry no email, represented by ''.
-- Preserve case-insensitive uniqueness for every real address while allowing many
-- external-only accounts. Build the replacement concurrently before dropping the old index.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS users_email_lower_external_idx
    ON public.users USING btree (lower(email))
    WHERE email <> '';

DROP INDEX CONCURRENTLY IF EXISTS public.users_email_lower_idx;

ALTER INDEX IF EXISTS public.users_email_lower_external_idx
    RENAME TO users_email_lower_idx;
