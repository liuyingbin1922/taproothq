package phoneauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	for input, want := range map[string]string{
		"13800138000":          "13800138000",
		"+86 138-0013-8000":    "13800138000",
		"0086 (138) 0013 8000": "13800138000",
	} {
		got, err := NormalizePhone(input)
		if err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "+1 202 555 0100", "123", "1380013800x"} {
		if _, err := NormalizePhone(input); err == nil {
			t.Errorf("NormalizePhone(%q) succeeded, want invalid phone", input)
		}
	}
}

func TestSMSBaoSendsJSONRequest(t *testing.T) {
	var query map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = map[string]string{}
		for key, values := range r.URL.Query() {
			query[key] = values[0]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]string{"taskId": "task-1"}})
	}))
	defer server.Close()
	client := NewSMSBaoClient("user", "api-key")
	client.baseURL = server.URL
	client.http = server.Client()
	if err := client.Send(context.Background(), "13800138000", "Code 012345\n@jobs.example #012345"); err != nil {
		t.Fatal(err)
	}
	if query["u"] != "user" || query["p"] != "api-key" || query["m"] != "13800138000" || query["f"] != "json" {
		t.Errorf("query = %v", query)
	}
	if query["c"] != "Code 012345\n@jobs.example #012345" {
		t.Errorf("content = %q", query["c"])
	}
}

func TestSMSBaoRejectsProviderFailureWithoutLeakingAPIKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 30, "msg": "invalid credentials"})
	}))
	defer server.Close()
	client := NewSMSBaoClient("user", "api-key")
	client.baseURL = server.URL
	client.http = server.Client()
	err := client.Send(context.Background(), "13800138000", "text")
	if err == nil || !strings.Contains(err.Error(), "30") {
		t.Fatalf("error = %v, want provider code", err)
	}
	if strings.Contains(err.Error(), "api-key") {
		t.Fatalf("error leaks API key: %v", err)
	}
}
