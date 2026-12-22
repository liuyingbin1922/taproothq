package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/platform/config"
)

type wechatStub struct {
	tokenProfile map[string]any
	userProfile  map[string]any
	tokenQuery   url.Values
	userQuery    url.Values
}

func stubWeChat(t *testing.T) (*httptest.Server, *wechatStub) {
	t.Helper()
	stub := &wechatStub{
		tokenProfile: map[string]any{"access_token": "access-token", "openid": "open-id", "unionid": "union-id"},
		userProfile:  map[string]any{"openid": "open-id", "unionid": "union-id", "nickname": "Candidate", "email": "untrusted@example.test"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/connect/qrconnect", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/sns/oauth2/access_token", func(w http.ResponseWriter, r *http.Request) {
		stub.tokenQuery = r.URL.Query()
		_ = json.NewEncoder(w).Encode(stub.tokenProfile)
	})
	mux.HandleFunc("/sns/userinfo", func(w http.ResponseWriter, r *http.Request) {
		stub.userQuery = r.URL.Query()
		_ = json.NewEncoder(w).Encode(stub.userProfile)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, stub
}

func wechatForTest(server *httptest.Server) *wechatProvider {
	return &wechatProvider{
		clientID:     "client-id",
		clientSecret: "client-secret",
		redirectURL:  "https://jobs.example/api/v1/auth/oauth/wechat/callback",
		authURL:      server.URL + "/connect/qrconnect",
		tokenURL:     server.URL + "/sns/oauth2/access_token",
		userinfoURL:  server.URL + "/sns/userinfo",
		client:       server.Client(),
	}
}

func TestWeChatAuthCodeURLUsesWeChatParameters(t *testing.T) {
	server, _ := stubWeChat(t)
	raw := wechatForTest(server).AuthCodeURL("state value")
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"appid":         "client-id",
		"redirect_uri":  "https://jobs.example/api/v1/auth/oauth/wechat/callback",
		"response_type": "code",
		"scope":         "snsapi_login",
		"state":         "state value",
	} {
		if got := u.Query().Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if u.Query().Has("client_id") || u.Fragment != "wechat_redirect" {
		t.Errorf("AuthCodeURL = %q, want WeChat parameters and fragment", raw)
	}
}

func TestWeChatFetchIdentityPrefersUnionIDAndNeverInventsEmail(t *testing.T) {
	server, stub := stubWeChat(t)
	got, err := wechatForTest(server).FetchIdentity(context.Background(), "auth-code")
	if err != nil {
		t.Fatalf("FetchIdentity: %v", err)
	}
	want := Identity{ProviderUserID: "union-id"}
	if got != want {
		t.Errorf("identity = %+v, want %+v", got, want)
	}
	for key, want := range map[string]string{"appid": "client-id", "secret": "client-secret", "code": "auth-code", "grant_type": "authorization_code"} {
		if got := stub.tokenQuery.Get(key); got != want {
			t.Errorf("token %s = %q, want %q", key, got, want)
		}
	}
	if stub.userQuery.Get("access_token") != "access-token" || stub.userQuery.Get("openid") != "open-id" {
		t.Errorf("userinfo query = %v", stub.userQuery)
	}
}

func TestWeChatFetchIdentityFallsBackToOpenID(t *testing.T) {
	server, stub := stubWeChat(t)
	delete(stub.tokenProfile, "unionid")
	delete(stub.userProfile, "unionid")
	got, err := wechatForTest(server).FetchIdentity(context.Background(), "auth-code")
	if err != nil {
		t.Fatal(err)
	}
	if got.ProviderUserID != "open-id" || got.Email != "" || got.EmailVerified {
		t.Errorf("identity = %+v, want open-id without email", got)
	}
}

func TestWeChatFetchIdentityRejectsProviderFailureWithoutLeakingSecret(t *testing.T) {
	server, stub := stubWeChat(t)
	stub.tokenProfile = map[string]any{"errcode": 40029, "errmsg": "invalid code"}
	_, err := wechatForTest(server).FetchIdentity(context.Background(), "auth-code")
	if err == nil || !strings.Contains(err.Error(), "40029") {
		t.Fatalf("error = %v, want provider code", err)
	}
	if strings.Contains(err.Error(), "client-secret") {
		t.Fatalf("error leaks client secret: %v", err)
	}
}

func TestWeChatFetchIdentityRequiresStableID(t *testing.T) {
	server, stub := stubWeChat(t)
	delete(stub.tokenProfile, "unionid")
	delete(stub.tokenProfile, "openid")
	delete(stub.userProfile, "unionid")
	delete(stub.userProfile, "openid")
	_, err := wechatForTest(server).FetchIdentity(context.Background(), "auth-code")
	if err == nil {
		t.Fatal("identity without unionid/openid succeeded")
	}
}

func TestNewWeChatReturnsAProvider(t *testing.T) {
	provider := NewWeChat(config.OAuthCredentials{ClientID: "id", ClientSecret: "secret"}, "https://jobs.example/callback")
	if provider.Name() != "wechat" {
		t.Errorf("Name = %q, want wechat", provider.Name())
	}
}
