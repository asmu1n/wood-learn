package wechat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/module/user"
)

type Client struct {
	config config.WeChat
	http   *http.Client
}

func New(cfg config.WeChat) *Client {
	return &Client{config: cfg, http: &http.Client{
		Timeout: cfg.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (c *Client) ExchangeCode(ctx context.Context, code string) (user.WeChatIdentity, error) {
	var identity user.WeChatIdentity
	if c.config.AppID == "" || c.config.AppSecret == "" {
		return identity, user.ErrLoginUnavailable
	}
	endpoint, err := url.Parse(c.config.Endpoint)
	if err != nil {
		return identity, user.ErrLoginUnavailable
	}
	endpoint.RawQuery = url.Values{
		"appid":      {c.config.AppID},
		"secret":     {c.config.AppSecret},
		"js_code":    {code},
		"grant_type": {"authorization_code"},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return identity, user.ErrLoginUnavailable
	}
	res, err := c.http.Do(req)
	if err != nil {
		// HTTP client errors can contain the query string with the app secret.
		return identity, user.ErrLoginUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return identity, fmt.Errorf("%w (HTTP %d)", user.ErrLoginUnavailable, res.StatusCode)
	}
	const bodyLimit = 64 * 1024
	body, err := io.ReadAll(io.LimitReader(res.Body, bodyLimit+1))
	if err != nil || len(body) > bodyLimit {
		return identity, user.ErrLoginUnavailable
	}
	var result struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return identity, user.ErrLoginUnavailable
	}
	switch result.ErrCode {
	case 40029, 40163:
		return identity, user.ErrInvalidLoginCode
	case 0:
		if result.OpenID == "" {
			return identity, user.ErrLoginUnavailable
		}
	default:
		return identity, fmt.Errorf("%w (WeChat %d)", user.ErrLoginUnavailable, result.ErrCode)
	}
	return user.WeChatIdentity{AppID: c.config.AppID, OpenID: result.OpenID}, nil
}
