//go:build integration

package phoneauth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/identity/accounts"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

type recordingSender struct {
	phones   []string
	contents []string
}

func (s *recordingSender) Send(_ context.Context, phone, content string) error {
	s.phones = append(s.phones, phone)
	s.contents = append(s.contents, content)
	return nil
}

func newPhoneService(t *testing.T) (*Service, *recordingSender, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.Pool(t)
	queries := db.New(pool)
	accountService := accounts.New(accounts.NewQueriesRepository(queries, pool), nil)
	sender := &recordingSender{}
	service := New(queries, accountService, sender, "test-secret", "https://jobs.example")
	service.newCode = func() (string, error) { return "012345", nil }
	return service, sender, pool
}

func TestPhoneCodeLifecycleCreatesAndReusesExternalOnlyAccount(t *testing.T) {
	service, sender, pool := newPhoneService(t)
	ctx := context.Background()
	if err := service.SendCode(ctx, "+86 138-0013-8000", "192.0.2.10"); err != nil {
		t.Fatalf("SendCode: %v", err)
	}
	if len(sender.phones) != 1 || sender.phones[0] != "13800138000" {
		t.Fatalf("sender phones = %v", sender.phones)
	}
	if !strings.HasSuffix(sender.contents[0], "\n@jobs.example #012345") {
		t.Fatalf("SMS is not origin-bound: %q", sender.contents[0])
	}
	if _, err := service.VerifyCode(ctx, "13800138000", "999999"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("wrong code error = %v", err)
	}
	userID, err := service.VerifyCode(ctx, "13800138000", "012345")
	if err != nil || userID == 0 {
		t.Fatalf("VerifyCode = %d, %v", userID, err)
	}
	if _, err := service.VerifyCode(ctx, "13800138000", "012345"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("reused code error = %v, want ErrInvalidCode", err)
	}
	var identityOwner int64
	if err := pool.QueryRow(ctx, `SELECT user_id FROM user_identities WHERE provider = 'phone' AND provider_user_id = '13800138000'`).Scan(&identityOwner); err != nil {
		t.Fatal(err)
	}
	if identityOwner != userID {
		t.Fatalf("identity owner = %d, want %d", identityOwner, userID)
	}
	var email string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "" {
		t.Fatalf("phone account email = %q, want empty", email)
	}

	service.now = func() time.Time { return time.Now().Add(61 * time.Second) }
	if err := service.SendCode(ctx, "13800138000", "192.0.2.10"); err != nil {
		t.Fatalf("second SendCode: %v", err)
	}
	again, err := service.VerifyCode(ctx, "13800138000", "012345")
	if err != nil || again != userID {
		t.Fatalf("returning phone account = %d, %v; want %d", again, err, userID)
	}
}

func TestPhoneCodeEnforcesAttemptsAndSendLimits(t *testing.T) {
	service, sender, _ := newPhoneService(t)
	ctx := context.Background()
	if err := service.SendCode(ctx, "13800138000", "192.0.2.20"); err != nil {
		t.Fatal(err)
	}
	if err := service.SendCode(ctx, "13800138000", "192.0.2.20"); !errors.Is(err, ErrResendTooSoon) {
		t.Fatalf("immediate resend error = %v", err)
	}
	for range 5 {
		if _, err := service.VerifyCode(ctx, "13800138000", "999999"); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("wrong code error = %v", err)
		}
	}
	if _, err := service.VerifyCode(ctx, "13800138000", "012345"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("code survived five failed attempts: %v", err)
	}

	now := time.Now()
	for i := 1; i <= 3; i++ {
		service.now = func() time.Time { return now.Add(time.Duration(i) * 61 * time.Second) }
		if err := service.SendCode(ctx, "13800138000", "192.0.2.20"); err != nil {
			t.Fatalf("send %d: %v", i+1, err)
		}
	}
	service.now = func() time.Time { return now.Add(4 * 61 * time.Second) }
	if err := service.SendCode(ctx, "13800138000", "192.0.2.20"); !errors.Is(err, ErrPhoneSendLimit) {
		t.Fatalf("fifth daily send error = %v", err)
	}
	if len(sender.phones) != 4 {
		t.Fatalf("sender calls = %d, want 4", len(sender.phones))
	}
}

func TestPhoneCodeNetworkLimit(t *testing.T) {
	service, _, _ := newPhoneService(t)
	ctx := context.Background()
	// Each unique valid number is independent of the per-phone daily limit.
	for i := 0; i < 20; i++ {
		phone := fmt.Sprintf("13%09d", i)
		if err := service.SendCode(ctx, phone, "192.0.2.30"); err != nil {
			t.Fatalf("network send %d: %v", i+1, err)
		}
	}
	if err := service.SendCode(ctx, "13800138000", "192.0.2.30"); !errors.Is(err, ErrNetworkSendLimit) {
		t.Fatalf("21st network send error = %v", err)
	}
}
