package captchaview

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
)

const VKLoginURL = "https://id.vk.ru/account/"

var authSubmissionPending atomic.Bool
var authLastSubmission atomic.Pointer[[32]byte]
var authManual atomic.Bool

func beginManualAuth() { authLastSubmission.Store(nil); authManual.Store(true) }

// The login process has no Wails bridge, file uploads, arbitrary navigation or
// camera/microphone access. Native cookie APIs include HttpOnly cookies.
func ValidAuthURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	// VK ID redirects through vk.id, vk-portal.net and external 2FA/SSO.
	// As on Android, permit HTTPS navigation, but never application/file schemes.
	return u.Hostname() != ""
}

type VKSession struct {
	Cookies   string `json:"cookies"`
	UserAgent string `json:"ua"`
}

type authCookie struct{ name, value, domain, path string }

// Match Android's cookie precedence: host-only login.vk.ru cookies win over
// id.*, base-domain and .com cookies. No unrelated SSO cookies are exported.
func mergeAuthCookies(cookies []authCookie) string {
	cookies = append([]authCookie(nil), cookies...)
	sort.SliceStable(cookies, func(i, j int) bool {
		// Parent-domain cookies first; the most specific cookie wins even
		// when the native cookie store enumerates them in a different order.
		a := strings.ToLower(strings.TrimPrefix(cookies[i].domain, "."))
		b := strings.ToLower(strings.TrimPrefix(cookies[j].domain, "."))
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return cookies[i].domain < cookies[j].domain
	})
	hosts := []string{"id.vk.com", "vk.com", "login.vk.com", "id.vk.ru", "m.vk.ru", "vk.ru", "login.vk.ru"}
	values := make(map[string]string)
	var names []string
	for _, host := range hosts {
		for _, c := range cookies {
			domain := strings.ToLower(strings.TrimPrefix(c.domain, "."))
			if domain == "" || (host != domain && !(strings.HasPrefix(c.domain, ".") && strings.HasSuffix(host, "."+domain))) {
				continue
			}
			if c.path != "/" || c.name == "" || strings.ContainsAny(c.name, ";=\r\n\x00") || strings.ContainsAny(c.value, ";\r\n\x00") {
				continue
			}
			if _, exists := values[c.name]; !exists {
				names = append(names, c.name)
			}
			values[c.name] = c.value
		}
	}
	var parts []string
	for _, name := range names {
		parts = append(parts, name+"="+values[name])
	}
	return strings.Join(parts, "; ")
}

func validSession(s VKSession) bool {
	if len(s.Cookies) > 48*1024 || len(s.UserAgent) > 2048 || strings.ContainsAny(s.Cookies+s.UserAgent, "\r\n\x00") {
		return false
	}
	r := &http.Request{Header: http.Header{"Cookie": {s.Cookies}}}
	for _, c := range r.Cookies() {
		if (c.Name == "remixsid" || c.Name == "remixsid6") && c.Value != "" && !strings.EqualFold(c.Value, "DELETED") {
			return true
		}
	}
	return false
}

// Called only from trusted native code on an explicit Continue button press.
// Nothing is read with document.cookie or sent through page-controlled IPC.
func emitVKSession(cookies, ua string) bool {
	s := VKSession{cookies, ua}
	manual := authManual.Swap(false)
	if !validSession(s) {
		if manual {
			fmt.Println("INCOMPLETE")
		}
		return false
	}
	if !authSubmissionPending.CompareAndSwap(false, true) {
		return false
	}
	hash := sha256.Sum256([]byte(s.Cookies))
	if last := authLastSubmission.Load(); last != nil && *last == hash {
		authSubmissionPending.Store(false)
		return false
	}
	authLastSubmission.Store(&hash)
	b, err := json.Marshal(s)
	if err != nil {
		return false
	}
	fmt.Println("SESSION " + string(b))
	return false // The parent verifies first and sends "accepted" to close.
}

// Login must not be called while a nonworking VPN captures browser traffic.
// Closing/cancelling the child cancels login; cookies never enter UI events.
func Login(ctx context.Context, labels Labels, commands chan string, verify func(context.Context, VKSession) (VKSession, error)) (VKSession, error) {
	return loginWithRunner(ctx, labels, commands, verify, runProcess)
}

func loginWithRunner(ctx context.Context, labels Labels, commands chan string, verify func(context.Context, VKSession) (VKSession, error), run runFunc) (VKSession, error) {
	var result VKSession
	err := run(ctx, childConfig{Auth: true, URL: VKLoginURL, Labels: labels}, commands, func(event string) {
		if event == "INCOMPLETE" {
			_, _ = verify(ctx, VKSession{})
			select {
			case commands <- "rejected":
			case <-ctx.Done():
			}
			return
		}
		if raw, ok := strings.CutPrefix(event, "SESSION "); ok {
			var s VKSession
			if json.Unmarshal([]byte(raw), &s) == nil && validSession(s) {
				verified, err := verify(ctx, s)
				command := "rejected"
				if err == nil {
					result = verified
					command = "accepted"
				}
				select {
				case commands <- command:
				case <-ctx.Done():
				}
			}
		}
	})
	if ctx.Err() != nil {
		return VKSession{}, ctx.Err()
	}
	if err != nil && result.Cookies == "" {
		return VKSession{}, errors.New("VK sign-in window is unavailable")
	}
	if result.Cookies == "" {
		return VKSession{}, context.Canceled
	}
	return result, nil
}
