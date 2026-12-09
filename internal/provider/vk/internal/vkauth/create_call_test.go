package vkauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCreateCallOneRequestNoCookieLeakOrRetry(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		wantErr        error
		wantLink       string
	}{
		{"created", `{"response":{"call_id":"synthetic","join_link":"https://vk.ru/call/join/Synthetic_1"}}`, nil, "https://vk.ru/call/join/Synthetic_1"},
		{"permission", `{"error":{"error_code":15,"error_msg":"private synthetic detail"}}`, ErrCallPermission, ""},
		{"captcha", `{"error":{"error_code":14,"captcha_sid":"private synthetic detail"}}`, ErrCallCaptcha, ""},
		{"rate limit", `{"error":{"error_code":29}}`, ErrVKRateLimit, ""},
		{"expired", `{"error":{"error_code":5}}`, ErrSessionExpired, ""},
		{"unknown error", `{"error":{"error_code":999,"error_msg":"private synthetic detail"}}`, nil, ""},
		{"invalid JSON", `private synthetic detail`, nil, ""},
		{"invalid link", `{"response":{"join_link":"https://evil.test/call/join/private"}}`, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var creates atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := r.ParseForm(); err != nil {
					t.Error(err)
				}
				if r.URL.Path == "/web_token" {
					if r.Header.Get("Cookie") == "" {
						t.Error("missing login cookies")
					}
					fmt.Fprint(w, `{"type":"okay","data":{"access_token":"synthetic-web-token"}}`)
					return
				}
				if r.URL.Path != "/start_call" {
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
				if r.Header.Get("Cookie") != "" {
					t.Error("cookies leaked to API")
				}
				if r.Form.Get("access_token") != "synthetic-web-token" {
					t.Error("missing token")
				}
				if r.Method != http.MethodPost {
					t.Error("expected POST")
				}
				creates.Add(1)
				fmt.Fprint(w, tc.response)
			}))
			defer srv.Close()
			a := newTestAccount(t, srv, AccountConfig{Initial: SessionData{Cookies: "remixsid=synthetic"}})
			defer a.Close()
			link, err := a.CreateCall(context.Background())
			if link != tc.wantLink {
				t.Errorf("unexpected link: %q", link)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("error: %v", err)
			}
			if tc.wantLink != "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantLink == "" && err == nil {
				t.Fatal("expected error")
			}
			if err != nil && strings.Contains(err.Error(), "private synthetic detail") {
				t.Fatal("private response leaked")
			}
			if creates.Load() != 1 {
				t.Fatalf("calls.start invoked %d times", creates.Load())
			}
			if !a.HasSession() {
				t.Fatal("creation failure invalidated login")
			}
		})
	}
}

func TestCreateCallRequiresSessionAndHonorsCancellation(t *testing.T) {
	a := NewAccount(AccountConfig{})
	if _, err := a.CreateCall(context.Background()); !errors.Is(err, ErrSessionRequired) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.CreateCall(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCreateCallReloginDuringTokenRequestDoesNotCreate(t *testing.T) {
	var a *Account
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/web_token" {
			t.Error("must not create with a stale login")
		}
		if err := a.SetSession("remixsid=new-synthetic", ""); err != nil {
			t.Error(err)
		}
		fmt.Fprint(w, `{"type":"okay","data":{"access_token":"stale-synthetic-token"}}`)
	}))
	defer srv.Close()
	a = newTestAccount(t, srv, AccountConfig{Initial: SessionData{Cookies: "remixsid=old-synthetic"}})
	defer a.Close()
	if _, err := a.CreateCall(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCreatedCallURLValidation(t *testing.T) {
	for _, raw := range []string{"https://vk.ru/call/join/Synthetic_1", "https://vk.com/call/join/Synthetic-2"} {
		if !validCreatedCallLink(raw) {
			t.Errorf("rejected %s", raw)
		}
	}
	for _, raw := range []string{
		"http://vk.ru/call/join/demo", "https://vk.ru.evil.test/call/join/demo",
		"https://user@vk.ru/call/join/demo", "https://vk.ru:443/call/join/demo",
		"https://vk.ru/call/join/", "https://vk.ru/call/join/demo/extra",
		"https://vk.ru/call/join/demo?token=private", "https://vk.ru/call/join/%2Fdemo",
		"https://calls.myteam.mail.ru/join/demo",
	} {
		if validCreatedCallLink(raw) {
			t.Errorf("accepted %s", raw)
		}
	}
}
