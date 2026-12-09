package mobile

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
)

func TestCreateVKCallRetainsCompletedLinksWithoutRestoringOldLogin(t *testing.T) {
	SetStateDir(t.TempDir())
	defer SetStateDir("")
	defer ClearVKSession()
	for _, action := range []string{"rotation", "logout", "new login", "failure"} {
		t.Run(action, func(t *testing.T) {
			// Production requests are spaced; synthetic tests need no delay.
			vkLastCreateCall = time.Time{}
			if err := SetVKSession("remixsid=old-synthetic", "synthetic-UA"); err != nil {
				t.Fatal(err)
			}
			link, err := createVKCall(t.Context(), func(ctx context.Context, account *vk.Account) (string, error) {
				vkSessionMu.Lock()
				_, registered := vkAccounts[account]
				vkSessionMu.Unlock()
				if !registered {
					t.Fatal("temporary account is invisible to logout")
				}
				if err := account.SetSession("remixsid=rotated-synthetic", ""); err != nil {
					t.Fatal(err)
				}
				switch action {
				case "logout":
					if err := ClearVKSession(); err != nil {
						t.Fatal(err)
					}
				case "new login":
					if err := SetVKSession("remixsid=new-synthetic", ""); err != nil {
						t.Fatal(err)
					}
				case "failure":
					return "", vk.ErrCallPermission
				}
				return "https://vk.ru/call/join/Synthetic", nil
			})
			if action == "failure" {
				if !errors.Is(err, vk.ErrCallPermission) || link != "" {
					t.Fatal("unexpected failure result", err)
				}
			} else if err != nil || link == "" {
				t.Fatal("completed link was lost", err)
			}
			want := "remixsid=rotated-synthetic"
			if action == "logout" {
				want = ""
			} else if action == "new login" {
				want = "remixsid=new-synthetic"
			}
			if GetVKCookies() != want {
				t.Fatal("creation overwrote current login")
			}
			vkSessionMu.Lock()
			n := len(vkAccounts)
			vkSessionMu.Unlock()
			if n != 0 {
				t.Fatal("temporary account leaked")
			}
		})
	}
}

func TestCreateVKCallUsesActiveAccountWithoutDisconnect(t *testing.T) {
	SetStateDir(t.TempDir())
	defer SetStateDir("")
	defer ClearVKSession()
	vkLastCreateCall = time.Time{}
	if err := SetVKSession("remixsid=synthetic", ""); err != nil {
		t.Fatal(err)
	}
	account := vk.NewAccount(vk.AccountConfig{Initial: vk.SessionData{Cookies: "remixsid=synthetic"}})
	defer account.Close()
	vkSessionMu.Lock()
	gen := vkSessionGen
	vkSessionMu.Unlock()
	registerActiveVKAccount(account, gen)
	defer clearActiveVKAccount(account)
	_, err := createVKCall(t.Context(), func(ctx context.Context, actual *vk.Account) (string, error) {
		if actual != account {
			t.Fatal("live account was not reused")
		}
		return "https://vk.ru/call/join/Synthetic", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	vkSessionMu.Lock()
	current := activeAccount
	vkSessionMu.Unlock()
	if current != account || !account.HasSession() {
		t.Fatal("active connection was disturbed")
	}
}
