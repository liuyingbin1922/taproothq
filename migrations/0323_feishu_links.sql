-- Feishu/Lark chat links are candidate-owned and separate from Telegram links.
CREATE TABLE IF NOT EXISTS public.feishu_links (
    user_id bigint NOT NULL,
    chat_id text NOT NULL,
    linked_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT feishu_links_pkey PRIMARY KEY (user_id),
    CONSTRAINT feishu_links_chat_id_key UNIQUE (chat_id),
    CONSTRAINT feishu_links_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES public.users (id) ON DELETE CASCADE
);
