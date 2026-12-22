//go:build integration

package accounts_test

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/identity/accounts"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestWeChatAccountsNeedNoEmailAndKeepIdentityOwnership(t *testing.T) {
	pool := testdb.Pool(t)
	repo := accounts.NewQueriesRepository(db.New(pool), pool)
	service := accounts.New(repo, nil)
	ctx := context.Background()

	first, err := service.ResolveOAuthAccount(ctx, "wechat", "union-one", "", false)
	if err != nil {
		t.Fatalf("first account: %v", err)
	}
	second, err := service.ResolveOAuthAccount(ctx, "wechat", "union-two", "", false)
	if err != nil {
		t.Fatalf("second account without email: %v", err)
	}
	if first == second {
		t.Fatal("two WeChat identities resolved to one account")
	}
	again, err := service.ResolveOAuthAccount(ctx, "wechat", "union-one", "", false)
	if err != nil || again != first {
		t.Fatalf("returning identity = %d, %v; want %d", again, err, first)
	}

	rows, err := pool.Query(ctx, `SELECT u.email, u.email_verified, u.password_hash IS NULL
		FROM users u JOIN user_identities ui ON ui.user_id = u.id
		WHERE ui.provider = 'wechat' ORDER BY u.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var email string
		var verified, passwordless bool
		if err := rows.Scan(&email, &verified, &passwordless); err != nil {
			t.Fatal(err)
		}
		if email != "" || verified || !passwordless {
			t.Errorf("external-only account email=%q verified=%v passwordless=%v", email, verified, passwordless)
		}
		count++
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	if count != 2 {
		t.Fatalf("external-only account count = %d, want 2", count)
	}
}
