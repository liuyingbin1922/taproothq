package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/application/jobtracking"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/platform/db"
)

type fakeFeishuLinkStore struct {
	byUser   map[int64]string
	upserted []db.UpsertFeishuLinkParams
	deleted  []int64
}

func (f *fakeFeishuLinkStore) UpsertFeishuLink(_ context.Context, arg db.UpsertFeishuLinkParams) error {
	if f.byUser == nil {
		f.byUser = map[int64]string{}
	}
	f.byUser[arg.UserID] = arg.ChatID
	f.upserted = append(f.upserted, arg)
	return nil
}
func (f *fakeFeishuLinkStore) GetFeishuLink(_ context.Context, userID int64) (db.FeishuLink, error) {
	chatID, ok := f.byUser[userID]
	if !ok {
		return db.FeishuLink{}, pgx.ErrNoRows
	}
	return db.FeishuLink{UserID: userID, ChatID: chatID}, nil
}
func (f *fakeFeishuLinkStore) GetUserIDByFeishuChat(_ context.Context, chatID string) (int64, error) {
	for userID, linked := range f.byUser {
		if linked == chatID {
			return userID, nil
		}
	}
	return 0, pgx.ErrNoRows
}
func (f *fakeFeishuLinkStore) DeleteFeishuLink(_ context.Context, userID int64) error {
	delete(f.byUser, userID)
	f.deleted = append(f.deleted, userID)
	return nil
}
func (f *fakeFeishuLinkStore) GetJobBySlug(context.Context, string) (db.Job, error) {
	return db.Job{}, pgx.ErrNoRows
}

func TestFeishuWebhook_StartTokenBindsTheChat(t *testing.T) {
	links := &fakeFeishuLinkStore{}
	h := newFeishuHandlers(links, "jwt-secret", "id", "secret", "expected", "https://jobs.example", &feishuSearcher{})
	sender := &fakeFeishuSender{}
	h.sender = sender
	token := h.linkTokens.Issue(42)
	content, _ := json.Marshal(map[string]string{"text": "/start " + token})
	raw, _ := json.Marshal(map[string]any{
		"header": map[string]any{"event_type": "im.message.receive_v1", "token": "expected"},
		"event":  map[string]any{"message": map[string]any{"chat_id": "chat-1", "message_type": "text", "content": string(content)}},
	})
	app := fiber.New()
	app.Post("/api/v1/bot/feishu", h.FeishuWebhook)
	req := httptest.NewRequest(fiber.MethodPost, "/api/v1/bot/feishu", strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if len(links.upserted) != 1 || links.upserted[0].UserID != 42 || links.upserted[0].ChatID != "chat-1" {
		t.Fatalf("link writes=%+v", links.upserted)
	}
	if len(sender.calls) != 1 || !strings.Contains(sender.calls[0], "Linked") {
		t.Fatalf("replies=%v", sender.calls)
	}
}

func TestFeishuLink_StatusAndUnlinkAreOwnerScoped(t *testing.T) {
	links := &fakeFeishuLinkStore{byUser: map[int64]string{42: "chat-1"}}
	h := newFeishuHandlers(links, "jwt-secret", "id", "secret", "expected", "https://jobs.example", &feishuSearcher{})
	issuer := auth.NewIssuer("test-secret", time.Hour)
	cookie, err := issuer.Issue(42, testTokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	h.register(app.Group("/api/v1"), middleware{cookie: auth.RequireAuth(issuer, testVersions)})

	req := httptest.NewRequest(fiber.MethodGet, "/api/v1/me/feishu", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Linked bool   `json:"linked"`
			ChatID string `json:"chat_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !body.Data.Linked || body.Data.ChatID != "chat-1" {
		t.Fatalf("status body=%+v", body)
	}

	req = httptest.NewRequest(fiber.MethodDelete, "/api/v1/me/feishu", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != fiber.StatusNoContent || len(links.deleted) != 1 || links.deleted[0] != 42 {
		t.Fatalf("unlink status=%d deleted=%v", resp.StatusCode, links.deleted)
	}
}

type fakeFeishuTracker struct {
	userID int64
	slug   string
	source string
}

func (f *fakeFeishuTracker) SaveJob(_ context.Context, userID int64, slug string) (jobtracking.Interaction, error) {
	f.userID, f.slug = userID, slug
	return jobtracking.Interaction{}, nil
}
func (f *fakeFeishuTracker) Dismiss(_ context.Context, userID int64, slug string) (jobtracking.Interaction, error) {
	f.userID, f.slug = userID, slug
	return jobtracking.Interaction{}, nil
}
func (f *fakeFeishuTracker) MarkApplied(_ context.Context, userID int64, slug, source string) (jobtracking.Interaction, error) {
	f.userID, f.slug, f.source = userID, slug, source
	return jobtracking.Interaction{}, nil
}

func TestFeishuWebhook_LinkedCommandRunsAsTheLinkedOwner(t *testing.T) {
	links := &fakeFeishuLinkStore{byUser: map[int64]string{42: "chat-1"}}
	h := newFeishuHandlers(links, "jwt-secret", "id", "secret", "expected", "https://jobs.example", &feishuSearcher{})
	sender := &fakeFeishuSender{}
	h.sender = sender
	tracker := &fakeFeishuTracker{}
	h.commands.WithTracker(tracker, "feishu")
	content, _ := json.Marshal(map[string]string{"text": "applied go-acme"})
	raw, _ := json.Marshal(map[string]any{
		"header": map[string]any{"event_type": "im.message.receive_v1", "token": "expected"},
		"event":  map[string]any{"message": map[string]any{"chat_id": "chat-1", "message_type": "text", "content": string(content)}},
	})
	req := httptest.NewRequest(fiber.MethodPost, "/api/v1/bot/feishu", strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	app := fiber.New()
	app.Post("/api/v1/bot/feishu", h.FeishuWebhook)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK || tracker.userID != 42 || tracker.slug != "go-acme" || tracker.source != "feishu" {
		t.Fatalf("status=%d tracker=%+v", resp.StatusCode, tracker)
	}
}

func TestFeishuLink_IssuesAShortLivedLinkToken(t *testing.T) {
	h := newFeishuHandlers(&fakeFeishuLinkStore{}, "jwt-secret", "id", "secret", "expected", "https://jobs.example", &feishuSearcher{})
	issuer := auth.NewIssuer("test-secret", time.Hour)
	cookie, _ := issuer.Issue(42, testTokenVersion)
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	h.register(app.Group("/api/v1"), middleware{cookie: auth.RequireAuth(issuer, testVersions)})
	req := httptest.NewRequest(fiber.MethodPost, "/api/v1/me/feishu/link", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Data struct {
			Token        string `json:"token"`
			Instructions string `json:"instructions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK || !strings.Contains(body.Data.Instructions, "/start ") {
		t.Fatalf("status=%d body=%+v", resp.StatusCode, body)
	}
	userID, err := h.linkTokens.Parse(body.Data.Token)
	if err != nil || userID != 42 {
		t.Fatalf("issued token user=%d err=%v", userID, err)
	}
}
