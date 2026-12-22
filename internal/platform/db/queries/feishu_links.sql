-- name: UpsertFeishuLink :exec
-- Link or relink one user's chat. The unique chat_id prevents moving another user's chat.
INSERT INTO feishu_links (user_id, chat_id)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE
SET chat_id = EXCLUDED.chat_id, linked_at = now();

-- name: GetFeishuLink :one
SELECT user_id, chat_id, linked_at FROM feishu_links WHERE user_id = $1;

-- name: GetUserIDByFeishuChat :one
SELECT user_id FROM feishu_links WHERE chat_id = $1;

-- name: DeleteFeishuLink :exec
DELETE FROM feishu_links WHERE user_id = $1;
