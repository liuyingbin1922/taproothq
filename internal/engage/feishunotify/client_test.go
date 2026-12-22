package feishunotify_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/strelov1/freehire/internal/engage/feishunotify"
)

func TestClientCachesTokenAndSendsText(t *testing.T) {
	var tokens, sends atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			tokens.Add(1)
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["app_id"] != "cli_test" || body["app_secret"] != "secret" {
				t.Errorf("unexpected token request: %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "tenant-token", "expire": 3600})
		case "/open-apis/im/v1/messages":
			sends.Add(1)
			if r.URL.Query().Get("receive_id_type") != "chat_id" || r.Header.Get("Authorization") != "Bearer tenant-token" {
				t.Errorf("unexpected send headers/query: %v %v", r.Header, r.URL.Query())
			}
			var body struct {
				ReceiveID string `json:"receive_id"`
				MsgType   string `json:"msg_type"`
				Content   string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			var content map[string]string
			if err := json.Unmarshal([]byte(body.Content), &content); err != nil {
				t.Error(err)
			}
			if body.ReceiveID != "chat-1" || body.MsgType != "text" || content["text"] != "new job" {
				t.Errorf("unexpected send: %+v / %+v", body, content)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := feishunotify.NewClientWithBase("cli_test", "secret", server.URL)
	for range 2 {
		if err := client.SendText(context.Background(), "chat-1", "new job"); err != nil {
			t.Fatal(err)
		}
	}
	if tokens.Load() != 1 || sends.Load() != 2 {
		t.Fatalf("tokens=%d sends=%d, want 1 and 2", tokens.Load(), sends.Load())
	}
}

func TestClientRefreshesExpiredToken(t *testing.T) {
	var tokens atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			tokens.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "token", "expire": 1})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0})
	}))
	defer server.Close()
	client := feishunotify.NewClientWithBase("id", "secret", server.URL)
	for range 2 {
		if err := client.SendText(context.Background(), "chat", "text"); err != nil {
			t.Fatal(err)
		}
	}
	if tokens.Load() != 2 {
		t.Fatalf("token calls=%d, want a refresh for an already-expired token", tokens.Load())
	}
}

func TestClientRejectsTokenFailureWithoutSending(t *testing.T) {
	var sends atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/im/v1/messages" {
			sends.Add(1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 10003, "msg": "invalid credentials"})
	}))
	defer server.Close()
	client := feishunotify.NewClientWithBase("id", "secret", server.URL)
	err := client.SendText(context.Background(), "chat", "text")
	if err == nil || !strings.Contains(err.Error(), "10003") || sends.Load() != 0 {
		t.Fatalf("err=%v sends=%d, want token failure and no send", err, sends.Load())
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatal("error leaks the app secret")
	}
}

func TestSendTextTruncatesAt4000Runes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "token", "expire": 3600})
			return
		}
		var body struct {
			Content string `json:"content"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		var content map[string]string
		_ = json.Unmarshal([]byte(body.Content), &content)
		if got := len([]rune(content["text"])); got != 4000 {
			t.Errorf("text runes=%d, want 4000", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0})
	}))
	defer server.Close()
	client := feishunotify.NewClientWithBase("id", "secret", server.URL)
	if err := client.SendText(context.Background(), "chat", strings.Repeat("界", 4001)); err != nil {
		t.Fatal(err)
	}
}
