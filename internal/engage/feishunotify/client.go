// Package feishunotify implements the small Feishu/Lark API surface used for notifications.
package feishunotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const defaultAPIBase = "https://open.feishu.cn"

// MaxMessageLen is the plain-text body bound the notifier renders within.
const MaxMessageLen = 4000

// Client sends Feishu messages with a cached tenant token.
type Client struct {
	appID     string
	appSecret string
	base      string
	http      *http.Client

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

func NewClient(appID, appSecret string) *Client {
	return NewClientWithBase(appID, appSecret, defaultAPIBase)
}

// NewClientWithBase uses a custom API base, allowing a Lark endpoint or a test server.
func NewClientWithBase(appID, appSecret, baseURL string) *Client {
	return &Client{appID: appID, appSecret: appSecret, base: baseURL, http: &http.Client{Timeout: 10 * time.Second}}
}

// SendText sends a plain-text message to a chat, capped at 4000 Unicode code points.
func (c *Client) SendText(ctx context.Context, chatID, text string) error {
	token, err := c.tenantToken(ctx)
	if err != nil {
		return err
	}
	runes := []rune(text)
	if len(runes) > MaxMessageLen {
		text = string(runes[:MaxMessageLen])
	}
	content, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	return c.post(ctx, "/open-apis/im/v1/messages?receive_id_type=chat_id", token, map[string]any{
		"receive_id": chatID,
		"msg_type":   "text",
		"content":    string(content),
	})
}

func (c *Client) tenantToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Add(time.Minute).Before(c.expiresAt) {
		return c.token, nil
	}
	var response struct {
		Code    int    `json:"code"`
		Message string `json:"msg"`
		Token   string `json:"tenant_access_token"`
		Expire  int64  `json:"expire"`
	}
	if err := c.post(ctx, "/open-apis/auth/v3/tenant_access_token/internal", "", map[string]string{
		"app_id": c.appID, "app_secret": c.appSecret,
	}, &response); err != nil {
		return "", err
	}
	if response.Code != 0 || response.Token == "" {
		return "", fmt.Errorf("feishu: token request failed (%d): %s", response.Code, response.Message)
	}
	if response.Expire <= 0 {
		response.Expire = 7200
	}
	c.token = response.Token
	c.expiresAt = time.Now().Add(time.Duration(response.Expire) * time.Second)
	return c.token, nil
}

func (c *Client) post(ctx context.Context, path, bearer string, body any, response ...any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("feishu: request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("feishu: request returned %s", resp.Status)
	}
	var envelope struct {
		Code    int    `json:"code"`
		Message string `json:"msg"`
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if len(response) > 0 {
		if err := decoder.Decode(response[0]); err != nil {
			return fmt.Errorf("feishu: decode response: %w", err)
		}
	} else if err := decoder.Decode(&envelope); err != nil {
		return fmt.Errorf("feishu: decode response: %w", err)
	}
	if envelope.Code != 0 {
		return fmt.Errorf("feishu: request failed (%d): %s", envelope.Code, envelope.Message)
	}
	return nil
}
