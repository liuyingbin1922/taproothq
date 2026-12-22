-- name: ConsumeSMSNetworkLimit :execrows
-- One atomic increment per network key and fixed one-hour window. No returned row
-- means the limit was already reached; an expired window starts again at one.
INSERT INTO auth_rate_limits (key, count, expires_at)
VALUES (sqlc.arg(key), 1, sqlc.arg(now)::timestamptz + interval '1 hour')
ON CONFLICT (key) DO UPDATE
SET count = CASE WHEN auth_rate_limits.expires_at <= sqlc.arg(now)::timestamptz THEN 1 ELSE auth_rate_limits.count + 1 END,
    expires_at = CASE WHEN auth_rate_limits.expires_at <= sqlc.arg(now)::timestamptz THEN sqlc.arg(now)::timestamptz + interval '1 hour' ELSE auth_rate_limits.expires_at END
WHERE auth_rate_limits.expires_at <= sqlc.arg(now)::timestamptz
   OR auth_rate_limits.count < sqlc.arg(max_count)::bigint;

-- name: IssuePhoneCode :one
-- Replace the phone's active code, but only after 60 seconds and below four sends
-- in the current 24-hour window. The upsert's lock makes concurrent sends serial.
INSERT INTO phone_verifications (phone, code_hash, expires_at, attempts, last_sent_at, window_started_at, send_count)
VALUES (sqlc.arg(phone), sqlc.arg(code_hash), sqlc.arg(expires_at)::timestamptz, 0,
        sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz, 1)
ON CONFLICT (phone) DO UPDATE
SET code_hash = EXCLUDED.code_hash,
    expires_at = EXCLUDED.expires_at,
    attempts = 0,
    last_sent_at = EXCLUDED.last_sent_at,
    window_started_at = CASE WHEN phone_verifications.window_started_at <= sqlc.arg(now)::timestamptz - interval '24 hours'
                             THEN sqlc.arg(now)::timestamptz ELSE phone_verifications.window_started_at END,
    send_count = CASE WHEN phone_verifications.window_started_at <= sqlc.arg(now)::timestamptz - interval '24 hours'
                      THEN 1 ELSE phone_verifications.send_count + 1 END
WHERE phone_verifications.last_sent_at <= sqlc.arg(now)::timestamptz - interval '60 seconds'
  AND (phone_verifications.window_started_at <= sqlc.arg(now)::timestamptz - interval '24 hours'
       OR phone_verifications.send_count < 4)
RETURNING phone;

-- name: GetPhoneCodeSendState :one
SELECT last_sent_at, window_started_at, send_count
FROM phone_verifications WHERE phone = $1;

-- name: ReadPhoneCodeForAttempt :one
-- A wrong guess commits its increment. Expired, absent and exhausted codes yield no
-- row and therefore share one indistinguishable invalid-code result.
UPDATE phone_verifications SET attempts = attempts + 1
WHERE phone = sqlc.arg(phone)
  AND expires_at > sqlc.arg(now)::timestamptz
  AND attempts < 5
RETURNING code_hash;

-- name: DeletePhoneCode :execrows
-- The hash predicate prevents verification of an older code from deleting a newer one.
DELETE FROM phone_verifications
WHERE phone = sqlc.arg(phone) AND code_hash = sqlc.arg(code_hash);
