package mobile

import (
	"context"
	"time"

	"github.com/samosvalishe/free-turn-proxy/internal/client/dnsdial"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
)

// VKProfile is native presentation metadata. Hosts must download and validate
// PhotoURL before exposing an avatar to the web UI, as they do during sign-in.
type VKProfile struct {
	UserID      int64
	DisplayName string
	ScreenName  string
	PhotoURL    string `json:"-"`
}

// RefreshVKProfile never stops or restarts the tunnel and never requests login.
// Its arguments and return types remain compatible with gomobile bindings.
func RefreshVKProfile() (*VKProfile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return refreshVKProfile(ctx, func(ctx context.Context, account *vk.Account) (vk.UserProfile, error) {
		return account.RefreshProfile(ctx)
	})
}

func refreshVKProfile(ctx context.Context, fetch func(context.Context, *vk.Account) (vk.UserProfile, error)) (*VKProfile, error) {
	initial, gen := loadMobileVKSession()
	vkSessionMu.Lock()
	if vkSessionGen != gen {
		vkSessionMu.Unlock()
		return nil, context.Canceled
	}
	active := activeAccount
	vkSessionMu.Unlock()
	account := active
	if account == nil {
		if initial.Cookies == "" {
			return nil, vk.ErrSessionRequired
		}
		// Do not write to disk until the mobile generation has been checked below.
		account = vk.NewAccount(vk.AccountConfig{Initial: initial, Dialer: dnsdial.AppDialer("auto")})
		defer account.Close()
	}
	profile, err := fetch(ctx, account)
	if err != nil {
		return nil, err
	}
	vkSessionMu.Lock()
	defer vkSessionMu.Unlock()
	if vkSessionGen != gen || activeAccount != active || ctx.Err() != nil {
		return nil, context.Canceled
	}
	if active == nil {
		updated := account.Cookies()
		if updated != initial.Cookies {
			initial.Cookies = updated
			vkSession = initial
			vkSessionGen++
			vk.SaveSession(vk.DefaultSessionPaths(), initial)
		}
	}
	return &VKProfile{UserID: profile.UserID, DisplayName: profile.DisplayName, ScreenName: profile.ScreenName, PhotoURL: profile.PhotoURL}, nil
}
