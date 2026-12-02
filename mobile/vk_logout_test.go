package mobile

import (
	"os"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
)

func TestLogoutInvalidatesAccountStillFinishingAfterStopTimeout(t *testing.T) {
	SetStateDir(t.TempDir())
	defer SetStateDir("")
	defer ClearVKSession()
	if err := SetVKSession("remixsid=synthetic-only", "synthetic-UA"); err != nil {
		t.Fatal(err)
	}
	acc := vk.NewAccount(vk.AccountConfig{StatePaths: vk.DefaultSessionPaths()})
	vkSessionMu.Lock()
	gen := vkSessionGen
	vkSessionMu.Unlock()
	registerActiveVKAccount(acc, gen)
	defer clearActiveVKAccount(acc)
	// Stop has detached the UI from this account, but a slow request could
	// still hold it. Logout must invalidate that request's cookie generation.
	vkSessionMu.Lock()
	activeAccount = nil
	vkSessionMu.Unlock()
	if err := ClearVKSession(); err != nil {
		t.Fatal(err)
	}
	if acc.HasSession() || HasVKSession() {
		t.Fatal("logout left account credentials in a finishing session")
	}
	for _, path := range vk.DefaultSessionPaths() {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("session file remained after logout", err)
		}
	}
}

func TestNewLoginInvalidatesDetachedAccountBeforeSaving(t *testing.T) {
	SetStateDir(t.TempDir())
	defer SetStateDir("")
	defer ClearVKSession()
	if err := SetVKSession("remixsid=synthetic-old", "synthetic-UA"); err != nil {
		t.Fatal(err)
	}
	acc := vk.NewAccount(vk.AccountConfig{StatePaths: vk.DefaultSessionPaths()})
	vkSessionMu.Lock()
	gen := vkSessionGen
	vkSessionMu.Unlock()
	registerActiveVKAccount(acc, gen)
	defer clearActiveVKAccount(acc)
	vkSessionMu.Lock()
	activeAccount = nil
	vkSessionMu.Unlock()
	if err := SetVKSession("remixsid=synthetic-new", "synthetic-UA"); err != nil {
		t.Fatal(err)
	}
	if acc.HasSession() {
		t.Fatal("old account can still rotate its cookies after replacement")
	}
	if got := GetVKCookies(); got != "remixsid=synthetic-new" {
		t.Fatal("new login was not retained")
	}
}
