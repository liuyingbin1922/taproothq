//go:build integration

package db_test

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestFeishuLinks_LinkLookupConflictAndDelete(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	var first, second int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('feishu-link-1@example.test') RETURNING id`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('feishu-link-2@example.test') RETURNING id`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	queries := db.New(pool)

	if err := queries.UpsertFeishuLink(ctx, db.UpsertFeishuLinkParams{UserID: first, ChatID: "chat-1"}); err != nil {
		t.Fatalf("link: %v", err)
	}
	link, err := queries.GetFeishuLink(ctx, first)
	if err != nil || link.ChatID != "chat-1" {
		t.Fatalf("GetFeishuLink = %+v, %v", link, err)
	}
	owner, err := queries.GetUserIDByFeishuChat(ctx, "chat-1")
	if err != nil || owner != first {
		t.Fatalf("owner = %d, %v; want %d", owner, err, first)
	}

	if err := queries.UpsertFeishuLink(ctx, db.UpsertFeishuLinkParams{UserID: second, ChatID: "chat-1"}); err == nil {
		t.Fatal("the same chat was allowed to move to another user")
	}
	owner, err = queries.GetUserIDByFeishuChat(ctx, "chat-1")
	if err != nil || owner != first {
		t.Fatalf("conflict changed the existing owner: %d, %v", owner, err)
	}

	if err := queries.UpsertFeishuLink(ctx, db.UpsertFeishuLinkParams{UserID: first, ChatID: "chat-2"}); err != nil {
		t.Fatalf("relink: %v", err)
	}
	if err := queries.DeleteFeishuLink(ctx, first); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if _, err := queries.GetFeishuLink(ctx, first); err == nil {
		t.Fatal("deleted link is still readable")
	}
}
