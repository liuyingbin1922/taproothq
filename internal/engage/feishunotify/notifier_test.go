package feishunotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/engage/notify"
)

func TestNotifierSendsPlainTextDigest(t *testing.T) {
	var sent struct {
		ChatID  string `json:"receive_id"`
		Type    string `json:"msg_type"`
		Content string `json:"content"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "token", "expire": 3600})
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0})
	}))
	defer server.Close()

	n := NewNotifier(NewClientWithBase("id", "secret", server.URL), "https://jobs.example/")
	message := notify.Message{Digests: []notify.Digest{{
		SavedSearchName: "Go <remote>",
		Total:           3,
		NotificationID:  42,
		Jobs: []notify.DigestJob{
			{Title: "Go Dev <platform>", Company: "Acme", Slug: "go-dev-acme", SalaryMin: 130000, SalaryMax: 170000, SalaryCurrency: "USD", SalaryPeriod: "year"},
			{Title: "Rustacean", Slug: "rustacean-foo"},
		},
	}}}
	if err := n.Send(context.Background(), notify.ChannelFeishu, "oc_chat", message); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if sent.ChatID != "oc_chat" || sent.Type != "text" {
		t.Fatalf("message envelope = %+v", sent)
	}
	var content map[string]string
	if err := json.Unmarshal([]byte(sent.Content), &content); err != nil {
		t.Fatal(err)
	}
	text := content["text"]
	for _, want := range []string{
		`3 new jobs for "Go <remote>"`,
		"• Go Dev <platform> — Acme · $130K—$170K / year",
		"https://jobs.example/jobs/go-dev-acme?utm_source=feishu-bot",
		"+ 1 more: https://jobs.example/jobs?utm_source=feishu-bot",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<b>") || strings.Contains(text, "<a href") {
		t.Errorf("Feishu text contains Telegram HTML:\n%s", text)
	}
}

func TestNotifierRenderBoundsLongDigestWithoutTruncatingItsLink(t *testing.T) {
	n := NewNotifier(NewClient("id", "secret"), "https://jobs.example")
	jobs := make([]notify.DigestJob, 20)
	for i := range jobs {
		jobs[i] = notify.DigestJob{
			Title:   strings.Repeat("资深平台工程师 ", 40),
			Company: "A Rather Long Company Name Incorporated",
			Slug:    "job-" + strconv.Itoa(i),
		}
	}
	got := n.render(notify.Message{Digests: []notify.Digest{{SavedSearchName: "big search", Total: len(jobs), Jobs: jobs, NotificationID: 42}}})

	if length := len([]rune(got)); length > MaxMessageLen {
		t.Fatalf("message has %d runes, limit %d", length, MaxMessageLen)
	}
	shown := strings.Count(got, "• ")
	if shown == 0 || shown >= notify.ListLimit {
		t.Fatalf("listed %d jobs, want the length bound to apply before %d", shown, notify.ListLimit)
	}
	wantTail := fmt.Sprintf("+ %d more: https://jobs.example/my/notifications/42/jobs?utm_source=feishu-bot", len(jobs)-shown)
	if !strings.Contains(got, wantTail) {
		t.Errorf("omitted jobs must keep an accurate count and a complete view-all link %q:\n%s", wantTail, got)
	}
}

func TestNotifierRenderBoundsALongSavedSearchName(t *testing.T) {
	n := NewNotifier(NewClient("id", "secret"), "https://jobs.example")
	got := n.render(notify.Message{Digests: []notify.Digest{{
		SavedSearchName: strings.Repeat("candidate supplied alert name ", 200),
		Total:           1,
		Jobs:            []notify.DigestJob{{Title: "Job", Slug: "job"}},
	}}})
	if length := len([]rune(got)); length > MaxMessageLen {
		t.Fatalf("message has %d runes, limit %d", length, MaxMessageLen)
	}
	if !strings.Contains(got, "https://jobs.example/jobs/job?utm_source=feishu-bot") {
		t.Fatalf("long heading displaced the job link:\n%s", got)
	}
}

func TestNotifierRenderFoldsAlertsThatDoNotFit(t *testing.T) {
	n := NewNotifier(NewClient("id", "secret"), "https://jobs.example")
	var message notify.Message
	for i := range 50 {
		message.Digests = append(message.Digests, notify.Digest{
			SavedSearchName: strings.Repeat("long alert name ", 6) + strconv.Itoa(i),
			Total:           1,
			Jobs:            []notify.DigestJob{{Title: "Job", Slug: "job"}},
		})
	}
	got := n.render(message)
	if length := len([]rune(got)); length > MaxMessageLen {
		t.Fatalf("message has %d runes, limit %d", length, MaxMessageLen)
	}
	if !strings.Contains(got, "more job alerts: https://jobs.example/my/notifications") {
		t.Errorf("missing folded alert link:\n%s", got)
	}
}
