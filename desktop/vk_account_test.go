package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/desktop/backend"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
	"github.com/samosvalishe/free-turn-proxy/mobile"
)

func TestVKAvatarOnlyUsesTrustedHTTPSCDNs(t *testing.T) {
	for _, raw := range []string{"https://sun1.userapi.com/photo.jpg", "https://vkuserphoto.ru/avatar", "https://vk.com/photo"} {
		if !validVKAvatarURL(raw) {
			t.Fatal("valid CDN rejected", raw)
		}
	}
	for _, raw := range []string{"http://sun.userapi.com/a", "https://userapi.com.evil.test/a", "https://user@userapi.com/a", "https://127.0.0.1/a", "file:///etc/passwd", "data:image/svg+xml,test", "https://userapi.com:8765/a"} {
		if validVKAvatarURL(raw) {
			t.Fatal("unsafe avatar source accepted", raw)
		}
	}
}

func TestManualVKCookieInputFormatsAndBounds(t *testing.T) {
	for _, raw := range []string{
		"remixsid=synthetic",
		"Cookie: remixsid=synthetic; other=value",
		"{\n\"cookies\":\"remixsid=synthetic\",\"ua\":\"synthetic-UA\"\n}",
	} {
		data, err := parseManualVKCookies(raw)
		if err != nil || !strings.Contains(data.Cookies, "remixsid=synthetic") {
			t.Fatal("valid manual input rejected", err)
		}
	}
	for _, raw := range []string{"", "not cookies", "{bad json}", "remixsid=synthetic\x00", strings.Repeat("x", 65537)} {
		if _, err := parseManualVKCookies(raw); err == nil {
			t.Fatal("invalid manual input accepted")
		}
	}
}

func TestManualVKCookiesReplaceAccountOnlyAfterVerification(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	mobile.SetStateDir(t.TempDir())
	defer mobile.SetStateDir("")
	defer mobile.ClearVKSession()
	for _, scenario := range []string{"rejected", "cancelled", "signed-out", "verified"} {
		t.Run(scenario, func(t *testing.T) {
			store, err := backend.NewStore()
			if err != nil {
				t.Fatal(err)
			}
			a := &App{ctx: t.Context(), store: store, engine: backend.NewEngine(store), vkProfile: &VKAccount{DisplayName: "Old account"}}
			if err := mobile.SetVKSession("remixsid=synthetic-old", "synthetic-UA"); err != nil {
				t.Fatal(err)
			}
			verify := func(ctx context.Context, data vk.SessionData) (vk.SessionData, vk.UserProfile, error) {
				if mobile.GetVKCookies() != "remixsid=synthetic-old" || a.vkProfile.DisplayName != "Old account" {
					t.Fatal("account replaced before verification")
				}
				if scenario == "rejected" {
					return vk.SessionData{}, vk.UserProfile{}, errors.New("secret=synthetic-do-not-forward")
				}
				if scenario == "cancelled" {
					a.cancelVKLogin()
				}
				if scenario == "signed-out" {
					if err := a.ClearVKSession(); err != nil {
						t.Fatal(err)
					}
				}
				return vk.SessionData{Cookies: "remixsid=synthetic-rotated"}, vk.UserProfile{DisplayName: "New account", UserID: 42}, nil
			}
			err = a.importVKCookies("remixsid=synthetic-input", verify)
			if scenario == "rejected" {
				if err == nil || strings.Contains(err.Error(), "synthetic-do-not-forward") {
					t.Fatal("verification error absent or unsafe", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "verified":
				if mobile.GetVKCookies() != "remixsid=synthetic-rotated" || a.vkProfile.DisplayName != "New account" {
					t.Fatal("verified account was not saved")
				}
			case "signed-out":
				if mobile.HasVKSession() {
					t.Fatal("late manual verification restored signed-out cookies")
				}
			default:
				if mobile.GetVKCookies() != "remixsid=synthetic-old" || a.vkProfile.DisplayName != "Old account" {
					t.Fatal("cancelled or rejected import changed the account")
				}
			}
			if a.VKAccount().Busy {
				t.Fatal("manual verification left account busy")
			}
		})
	}
}

func TestVKAccountWireSchemaHasOnlyPresentationMetadata(t *testing.T) {
	b, err := json.Marshal(VKAccount{Active: true, DisplayName: "Synthetic User", UserID: 42})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"cookies", "token", "password", "session", "userAgent"} {
		if strings.Contains(string(b), key) {
			t.Fatal("secret field in account response", key)
		}
	}
}

func TestProfileRefreshAppliesOnlyToTheCurrentAccount(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("core-state", 0700); err != nil {
		t.Fatal(err)
	}
	mobile.SetStateDir(t.TempDir())
	defer mobile.SetStateDir("")
	defer mobile.ClearVKSession()
	for _, scenario := range []string{"current", "new login", "logout", "different ID", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			if err := mobile.SetVKSession("remixsid=synthetic", ""); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a := &App{ctx: ctx, store: &backend.Store{}, vkRevision: 7, vkProfile: &VKAccount{UserID: 42, DisplayName: "id42"}}
			p := VKAccount{UserID: 42, DisplayName: "Synthetic User", Avatar: "synthetic-avatar"}
			switch scenario {
			case "new login":
				a.vkRevision++
			case "logout":
				if err := mobile.ClearVKSession(); err != nil {
					t.Fatal(err)
				}
			case "different ID":
				p.UserID = 99
			case "cancelled":
				cancel()
			}
			a.applyVKProfileRefresh(7, 42, p)
			if scenario == "current" {
				if a.vkProfile.DisplayName != "Synthetic User" || a.vkProfile.Avatar != "synthetic-avatar" {
					t.Fatal("profile refresh not applied")
				}
			} else if a.vkProfile.DisplayName != "id42" {
				t.Fatal("late response replaced current metadata")
			}
		})
	}
}
