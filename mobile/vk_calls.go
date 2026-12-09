package mobile

import (
	"context"
	"sync"
	"time"

	"github.com/samosvalishe/free-turn-proxy/internal/client/dnsdial"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
)

var vkCreateCallMu sync.Mutex
var vkLastCreateCall time.Time // protected by vkCreateCallMu

// CreateVKCall never stops the VPN or exposes account credentials.
// The active account serializes cookie rotation with credential requests. When
// disconnected, register a temporary account so logout/relogin can invalidate it.
func CreateVKCall() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return createVKCall(ctx, func(ctx context.Context, account *vk.Account) (string, error) {
		return account.CreateCall(ctx)
	})
}

func createVKCall(ctx context.Context, create func(context.Context, *vk.Account) (string, error)) (string, error) {
	if !vkCreateCallMu.TryLock() {
		return "", vk.ErrRateLimit
	}
	defer vkCreateCallMu.Unlock()
	// Shared spacing also covers multiple dialogs and direct bridge invocations.
	if wait := time.Until(vkLastCreateCall.Add(time.Second)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	vkLastCreateCall = time.Now()
	initial, gen := loadMobileVKSession()
	if initial.Cookies == "" {
		return "", vk.ErrSessionRequired
	}
	vkSessionMu.Lock()
	if vkSessionGen != gen || ctx.Err() != nil {
		vkSessionMu.Unlock()
		return "", context.Canceled
	}
	active := activeAccount
	vkSessionMu.Unlock()
	if active != nil {
		return create(ctx, active)
	}
	account := vk.NewAccount(vk.AccountConfig{Initial: initial, Dialer: dnsdial.AppDialer("auto")})
	defer account.Close()
	vkSessionMu.Lock()
	if vkSessionGen != gen || ctx.Err() != nil {
		vkSessionMu.Unlock()
		return "", context.Canceled
	}
	vkAccounts[account] = struct{}{}
	vkSessionMu.Unlock()
	defer func() {
		vkSessionMu.Lock()
		delete(vkAccounts, account)
		vkSessionMu.Unlock()
	}()
	link, err := create(ctx, account)
	vkSessionMu.Lock()
	if vkSessionGen == gen && activeAccount == nil {
		if updated := account.Cookies(); updated != initial.Cookies {
			initial.Cookies = updated
			vkSession = initial
			vkSessionGen++
			vk.SaveSession(vk.DefaultSessionPaths(), initial)
		}
	}
	vkSessionMu.Unlock()
	// Keep a successfully created link even if logout occurred while calls.start
	// was in flight: throwing it away would orphan a real remote call.
	return link, err
}
