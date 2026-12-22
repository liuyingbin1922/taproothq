package phoneauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/strelov1/freehire/internal/platform/safehttp"
)

// Sender delivers one already-rendered verification message.
type Sender interface {
	Send(ctx context.Context, phone, content string) error
}

// SMSBaoClient is the optional SMSBao transport. Credentials stay server-side.
type SMSBaoClient struct {
	user    string
	apiKey  string
	baseURL string
	http    *http.Client
}

func NewSMSBaoClient(user, apiKey string) *SMSBaoClient {
	return &SMSBaoClient{user: user, apiKey: apiKey, baseURL: "https://api.smsbao.com", http: safehttp.NewClient(10 * time.Second)}
}

func (c *SMSBaoClient) Send(ctx context.Context, phone, content string) error {
	if c.user == "" || c.apiKey == "" {
		return ErrSMSUnavailable
	}
	query := url.Values{"u": {c.user}, "p": {c.apiKey}, "m": {phone}, "c": {content}, "f": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/sms?"+query.Encode(), nil)
	if err != nil {
		return errors.New("smsbao: invalid request")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// The request URL contains the API key, so net/http's error must not escape.
		return errors.New("smsbao: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("smsbao: returned %s", resp.Status)
	}
	var result struct {
		Code *int `json:"code"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return fmt.Errorf("smsbao: decode response: %w", err)
	}
	if result.Code == nil {
		return errors.New("smsbao: response has no code")
	}
	if *result.Code != 0 {
		return fmt.Errorf("smsbao: provider code %d", *result.Code)
	}
	return nil
}
