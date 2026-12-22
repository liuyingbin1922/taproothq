package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/safehttp"
)

const (
	wechatAuthURL     = "https://open.weixin.qq.com/connect/qrconnect"
	wechatTokenURL    = "https://api.weixin.qq.com/sns/oauth2/access_token"
	wechatUserinfoURL = "https://api.weixin.qq.com/sns/userinfo"
)

// wechatProvider implements the WeChat Open Platform website-application flow.
// WeChat uses appid/secret query parameters and JSON rather than the standard
// OAuth token exchange, and normally supplies no email address.
type wechatProvider struct {
	clientID     string
	clientSecret string
	redirectURL  string
	authURL      string
	tokenURL     string
	userinfoURL  string
	client       *http.Client
}

func NewWeChat(creds config.OAuthCredentials, redirectURL string) Provider {
	return &wechatProvider{
		clientID:     creds.ClientID,
		clientSecret: creds.ClientSecret,
		redirectURL:  redirectURL,
		authURL:      wechatAuthURL,
		tokenURL:     wechatTokenURL,
		userinfoURL:  wechatUserinfoURL,
		client:       safehttp.NewClient(userinfoTimeout),
	}
}

func (p *wechatProvider) Name() string { return "wechat" }

func (p *wechatProvider) AuthCodeURL(state string) string {
	u, _ := url.Parse(p.authURL)
	query := u.Query()
	query.Set("appid", p.clientID)
	query.Set("redirect_uri", p.redirectURL)
	query.Set("response_type", "code")
	query.Set("scope", "snsapi_login")
	query.Set("state", state)
	u.RawQuery = query.Encode()
	u.Fragment = "wechat_redirect"
	return u.String()
}

type wechatToken struct {
	ErrCode     int    `json:"errcode"`
	AccessToken string `json:"access_token"`
	OpenID      string `json:"openid"`
	UnionID     string `json:"unionid"`
}

type wechatUser struct {
	ErrCode int    `json:"errcode"`
	OpenID  string `json:"openid"`
	UnionID string `json:"unionid"`
}

func (p *wechatProvider) FetchIdentity(ctx context.Context, code string) (Identity, error) {
	token, err := p.fetchToken(ctx, code)
	if err != nil {
		return Identity{}, err
	}
	var user wechatUser
	query := url.Values{"access_token": {token.AccessToken}, "openid": {token.OpenID}}
	if err := p.getJSON(ctx, p.userinfoURL+"?"+query.Encode(), &user); err != nil {
		return Identity{}, fmt.Errorf("wechat: userinfo: %w", err)
	}
	if user.ErrCode != 0 {
		return Identity{}, fmt.Errorf("wechat: userinfo provider code %d", user.ErrCode)
	}
	identityID := firstNonEmpty(user.UnionID, token.UnionID, user.OpenID, token.OpenID)
	if identityID == "" {
		return Identity{}, errors.New("wechat: userinfo has no unionid/openid")
	}
	// WeChat does not verify an email for account resolution. Identity ownership alone
	// determines the account; the accounts service keeps empty-email providers apart.
	return Identity{ProviderUserID: identityID}, nil
}

func (p *wechatProvider) fetchToken(ctx context.Context, code string) (wechatToken, error) {
	query := url.Values{
		"appid": {p.clientID}, "secret": {p.clientSecret},
		"code": {code}, "grant_type": {"authorization_code"},
	}
	var token wechatToken
	if err := p.getJSON(ctx, p.tokenURL+"?"+query.Encode(), &token); err != nil {
		return wechatToken{}, fmt.Errorf("wechat: token exchange: %w", err)
	}
	if token.ErrCode != 0 {
		return wechatToken{}, fmt.Errorf("wechat: token provider code %d", token.ErrCode)
	}
	if token.AccessToken == "" || token.OpenID == "" {
		return wechatToken{}, errors.New("wechat: token response lacks access_token/openid")
	}
	return token, nil
}

func (p *wechatProvider) getJSON(ctx context.Context, rawURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return errors.New("invalid provider request")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		// The URL contains credentials or access tokens; net/http errors include it.
		return errors.New("provider request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("provider returned %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxUserinfoBytes)).Decode(out)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
