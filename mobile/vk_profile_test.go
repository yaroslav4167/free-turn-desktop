package mobile

import (
	"context"
	"errors"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
)

func TestProfileRefreshRetainsCookiesAndRejectsLateLoginResults(t *testing.T) {
	SetStateDir(t.TempDir())
	defer SetStateDir("")
	defer ClearVKSession()
	for _, action := range []string{"refresh", "logout", "new login", "new connection"} {
		t.Run(action, func(t *testing.T) {
			if err := SetVKSession("remixsid=old", "synthetic-UA"); err != nil {
				t.Fatal(err)
			}
			var startedAccount *vk.Account
			fetch := func(ctx context.Context, a *vk.Account) (vk.UserProfile, error) {
				if err := a.SetSession("remixsid=rotated", ""); err != nil {
					t.Fatal(err)
				}
				switch action {
				case "logout":
					if err := ClearVKSession(); err != nil {
						t.Fatal(err)
					}
				case "new login":
					if err := SetVKSession("remixsid=new", ""); err != nil {
						t.Fatal(err)
					}
				case "new connection":
					startedAccount = vk.NewAccount(vk.AccountConfig{Initial: vk.SessionData{Cookies: "remixsid=old"}})
					vkSessionMu.Lock()
					gen := vkSessionGen
					vkSessionMu.Unlock()
					registerActiveVKAccount(startedAccount, gen)
				}
				return vk.UserProfile{UserID: 42, DisplayName: "Synthetic User"}, nil
			}
			p, err := refreshVKProfile(t.Context(), fetch)
			if startedAccount != nil {
				defer startedAccount.Close()
				defer clearActiveVKAccount(startedAccount)
			}
			if action == "refresh" {
				if err != nil || p == nil || p.UserID != 42 || GetVKCookies() != "remixsid=rotated" {
					t.Fatal("refresh lost verified metadata or rotated cookies", err)
				}
				s, ok := vk.LoadSession(vk.DefaultSessionPaths())
				if !ok || s.Cookies != "remixsid=rotated" {
					t.Fatal("rotation was not persisted")
				}
			} else {
				if !errors.Is(err, context.Canceled) || p != nil {
					t.Fatal("stale refresh was accepted", err)
				}
				want := ""
				if action == "new login" {
					want = "remixsid=new"
				}
				if action == "new connection" {
					want = "remixsid=old"
				}
				if GetVKCookies() != want {
					t.Fatal("stale refresh changed current session")
				}
			}
		})
	}
}
