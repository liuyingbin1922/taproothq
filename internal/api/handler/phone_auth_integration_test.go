//go:build integration

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/identity/auth/oauth"
	"github.com/strelov1/freehire/internal/identity/phoneauth"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

type recordingPhoneSender struct{ code string }

func (s *recordingPhoneSender) Send(_ context.Context, _, content string) error {
	match := regexp.MustCompile(`#(\d{6})$`).FindStringSubmatch(content)
	if len(match) == 2 {
		s.code = match[1]
	}
	return nil
}

func TestPhoneAuthHTTPFlow(t *testing.T) {
	pool := testdb.Pool(t)
	queries := db.New(pool)
	h := newAuthHandlers(queries, pool, auth.NewIssuer("test-secret", time.Hour), false, nil,
		oauth.NewRegistry(nil), "https://jobs.example", nil, nil)
	sender := &recordingPhoneSender{}
	h.phoneAuth = phoneauth.New(queries, h.accounts, sender, "test-secret", "https://jobs.example")
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	app.Get("/api/v1/auth/phone/status", h.PhoneAuthStatus)
	app.Post("/api/v1/auth/phone/send", h.requireSameOrigin(), h.SendPhoneCode)
	app.Post("/api/v1/auth/phone/verify", h.requireSameOrigin(), h.VerifyPhoneCode)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/auth/phone/status", nil))
	if err != nil {
		t.Fatal(err)
	}
	var status struct {
		Data struct {
			Enabled bool `json:"enabled"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || !status.Data.Enabled {
		t.Fatalf("status = %d, body = %+v", resp.StatusCode, status)
	}

	send := httptest.NewRequest(http.MethodPost, "/api/v1/auth/phone/send", strings.NewReader(`{"phone":"+86 138-0013-8000"}`))
	send.Header.Set("Content-Type", "application/json")
	send.Header.Set("Origin", "https://jobs.example")
	resp, err = app.Test(send)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || sender.code == "" {
		t.Fatalf("send status = %d, code present = %v", resp.StatusCode, sender.code != "")
	}
	resp.Body.Close()

	wrong := httptest.NewRequest(http.MethodPost, "/api/v1/auth/phone/verify", strings.NewReader(`{"phone":"13800138000","code":"999999"}`))
	wrong.Header.Set("Content-Type", "application/json")
	wrong.Header.Set("Origin", "https://jobs.example")
	resp, err = app.Test(wrong)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("wrong-code status = %d, want 401", resp.StatusCode)
	}

	verifyBody := `{"phone":"13800138000","code":"` + sender.code + `"}`
	verify := httptest.NewRequest(http.MethodPost, "/api/v1/auth/phone/verify", strings.NewReader(verifyBody))
	verify.Header.Set("Content-Type", "application/json")
	verify.Header.Set("Origin", "https://jobs.example")
	resp, err = app.Test(verify)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			ID    int64  `json:"id"`
			Email string `json:"email"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || body.Data.ID == 0 || body.Data.Email != "" {
		t.Fatalf("verify status = %d, body = %+v", resp.StatusCode, body)
	}
	if !strings.Contains(resp.Header.Get("Set-Cookie"), auth.CookieName+"=") {
		t.Fatal("successful phone verification did not issue a session cookie")
	}

	replay := httptest.NewRequest(http.MethodPost, "/api/v1/auth/phone/verify", strings.NewReader(verifyBody))
	replay.Header.Set("Content-Type", "application/json")
	replay.Header.Set("Origin", "https://jobs.example")
	resp, err = app.Test(replay)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("replayed-code status = %d, want 401", resp.StatusCode)
	}
}
