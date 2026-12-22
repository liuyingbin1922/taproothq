package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/search/search"
)

type fakeFeishuSender struct {
	calls []string
	err   error
}

func (f *fakeFeishuSender) SendText(_ context.Context, chatID, text string) error {
	f.calls = append(f.calls, chatID+"\n"+text)
	return f.err
}

type feishuSearcher struct {
	calls []search.SearchParams
}

func (f *feishuSearcher) Search(_ context.Context, p search.SearchParams) (search.SearchResult, error) {
	f.calls = append(f.calls, p)
	return search.SearchResult{Hits: []search.JobDocument{{Job: jobview.Job{
		PublicSlug: "go-acme", Title: "Go Engineer", Company: "Acme", Location: "Remote",
	}}}}, nil
}

func feishuTestApp(appID, secret, token string) (*fiber.App, *fakeFeishuSender, *feishuSearcher) {
	searcher := &feishuSearcher{}
	sender := &fakeFeishuSender{}
	h := newFeishuHandlers(&fakeFeishuLinkStore{}, "jwt-secret", appID, secret, token, "https://jobs.example", searcher)
	h.sender = sender
	app := fiber.New()
	app.Post("/api/v1/bot/feishu", h.FeishuWebhook)
	return app, sender, searcher
}

func TestFeishuWebhook_RefusesUnconfiguredAndForgedCalls(t *testing.T) {
	unconfigured, _, _ := feishuTestApp("", "", "")
	forged, _, _ := feishuTestApp("id", "secret", "expected")
	for _, tc := range []struct {
		name string
		app  *fiber.App
		want int
	}{
		{name: "unconfigured", app: unconfigured, want: fiber.StatusNotFound},
		{name: "wrong token", app: forged, want: fiber.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(fiber.MethodPost, "/api/v1/bot/feishu", strings.NewReader(`{"token":"wrong","type":"url_verification","challenge":"challenge"}`))
			req.Header.Set("Content-Type", "application/json")
			resp, err := tc.app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Fatalf("status=%d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestFeishuWebhook_AnswersURLVerification(t *testing.T) {
	app, _, _ := feishuTestApp("id", "secret", "expected")
	req := httptest.NewRequest(fiber.MethodPost, "/api/v1/bot/feishu", strings.NewReader(`{"token":"expected","type":"url_verification","challenge":"challenge-1"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK || body["challenge"] != "challenge-1" {
		t.Fatalf("status=%d body=%v", resp.StatusCode, body)
	}
}

func TestFeishuWebhook_ExecutesPublicSearch(t *testing.T) {
	app, sender, searcher := feishuTestApp("id", "secret", "expected")
	content, _ := json.Marshal(map[string]string{"text": "search go"})
	body := map[string]any{
		"schema": "2.0",
		"header": map[string]any{"event_type": "im.message.receive_v1", "token": "expected"},
		"event": map[string]any{"message": map[string]any{
			"chat_id": "chat-1", "message_type": "text", "content": string(content),
		}},
	}
	raw, _ := json.Marshal(body)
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
	if len(searcher.calls) != 1 || searcher.calls[0].Query != "go" {
		t.Fatalf("search calls=%+v", searcher.calls)
	}
	if len(sender.calls) != 1 || !strings.Contains(sender.calls[0], "chat-1") || !strings.Contains(sender.calls[0], "Go Engineer") {
		t.Fatalf("replies=%v", sender.calls)
	}
}
