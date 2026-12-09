package vkauth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var (
	ErrCallPermission = errors.New("VK call creation is not permitted")
	ErrCallCaptcha    = errors.New("VK call creation requires captcha")
)

// CreateCall performs exactly one mutating API request. Never retry calls.start:
// a lost response may already have created a call. It does not join/end calls,
// invalidate a session, or trigger the connection's sign-in/reconnect machinery.
func (a *Account) CreateCall(ctx context.Context) (string, error) {
	a.fetchMu.Lock()
	defer a.fetchMu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if a.nowFn().Unix() < a.backoffUntil.Load() {
		return "", ErrVKRateLimit
	}
	if err := a.throttle(ctx); err != nil {
		return "", err
	}
	cookies, ua, gen := a.sessionSnapshot()
	if cookies == "" {
		return "", ErrSessionRequired
	}
	client, err := a.ensureClient()
	if err != nil {
		return "", err
	}
	// Mint a fresh token without the destructive expiry/relogin cascade.
	token, rotated, err := mintWebToken(ctx, client, a.profile, a.ep, cookies, ua)
	if err != nil {
		return "", err
	}
	a.applyRotatedCookies(rotated, gen)
	_, _, currentGen := a.sessionSnapshot()
	if currentGen != gen || ctx.Err() != nil {
		return "", context.Canceled
	}
	var out struct {
		Response struct {
			JoinLink string `json:"join_link"`
		} `json:"response"`
		Error *vkAPIError `json:"error"`
	}
	_, err = postForm(ctx, client, a.profile, ua, a.ep.startCall,
		url.Values{"access_token": {token}}, "", nil, &out)
	if err != nil {
		// Network/parse errors can contain private response data. Do not expose it.
		return "", errors.New("VK call creation response unavailable; do not retry automatically")
	}
	if out.Error != nil {
		switch out.Error.Code {
		case 5, 1116:
			return "", ErrSessionExpired
		case 6, 9, 29:
			return "", ErrVKRateLimit
		case 14:
			return "", ErrCallCaptcha
		case 7, 15, 20, 27, 28:
			return "", ErrCallPermission
		default:
			return "", fmt.Errorf("VK call creation failed (code %d)", out.Error.Code)
		}
	}
	link := strings.TrimSpace(out.Response.JoinLink)
	if !validCreatedCallLink(link) {
		return "", errors.New("VK returned an invalid call link")
	}
	return link, nil
}

func validCreatedCallLink(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		(u.Host != "vk.ru" && u.Host != "vk.com") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	code := strings.TrimPrefix(u.Path, "/call/join/")
	return code != u.Path && code != "" && !strings.ContainsAny(code, "/\\ \t\r\n") && u.RawPath == ""
}
