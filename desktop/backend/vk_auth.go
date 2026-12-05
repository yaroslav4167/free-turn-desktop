package backend

import (
	"context"
	"errors"
	"time"

	"github.com/samosvalishe/free-turn-proxy/desktop/locale"
	"github.com/samosvalishe/free-turn-proxy/mobile"
)

func (e *Engine) SetAuthPresenter(presenter func(context.Context) (string, string, error)) {
	e.mu.Lock()
	e.authPresenter = presenter
	e.mu.Unlock()
}

// The WebView is a separate process and cannot inherit the core's protected
// sockets. Release the VPN first; otherwise an expired session would trap its
// own login traffic inside a tunnel with no usable TURN streams.
// Never block this callback: the core calls it while fetching credentials.
func (e *Engine) OnVKAuthRequired() {
	e.mu.Lock()
	if e.authRequired || e.activeProvider != "vk" || (e.preparing && e.planProvider != "vk") {
		e.mu.Unlock()
		return
	}
	generation, id, presenter := e.planGeneration, e.serverID, e.authPresenter
	base := e.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, 5*time.Minute)
	e.authRequired, e.authError, e.authCancel = true, "", cancel
	e.mu.Unlock()
	go func() {
		defer cancel()
		e.connectMu.Lock()
		e.mu.Lock()
		current := e.planGeneration == generation && e.authRequired && ctx.Err() == nil
		e.mu.Unlock()
		if !current {
			e.connectMu.Unlock()
			return
		}
		e.forceStop()
		e.connectMu.Unlock()

		var cookies, ua string
		var err error
		if presenter == nil {
			err = errors.New("VK sign-in window unavailable")
		} else {
			cookies, ua, err = presenter(ctx)
		}
		e.connectMu.Lock()
		e.mu.Lock()
		current = e.planGeneration == generation && e.authRequired
		e.mu.Unlock()
		if !current {
			e.connectMu.Unlock()
			return
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			err = mobile.SetVKSession(cookies, ua)
		}
		e.mu.Lock()
		if err != nil {
			// Native errors/cookies must not enter logs or diagnostics.
			e.authRequired = false
			e.preparationFailed = !errors.Is(err, context.Canceled)
			if e.preparationFailed {
				e.authError = locale.Text("Вход в VK не завершён. Повторите подключение, чтобы войти снова.", "VK sign-in was not completed. Connect again to retry.")
			}
		}
		e.mu.Unlock()
		e.connectMu.Unlock()
		if err != nil {
			return
		}
		srv, ok := e.store.Get(id)
		if !ok {
			e.mu.Lock()
			if e.planGeneration == generation {
				e.authRequired = false
				e.authError = locale.Text("Профиль подключения недоступен. Выберите другой профиль.", "The connection profile is unavailable. Select another profile.")
			}
			e.mu.Unlock()
			return
		}
		if err := e.connect(srv, &generation); err != nil && !errors.Is(err, context.Canceled) {
			e.mu.Lock()
			if e.serverID == id && e.planGeneration == generation+1 {
				e.authError = locale.Text("Не удалось подключиться после входа в VK. Повторите подключение.", "Could not connect after VK sign-in. Please connect again.")
			}
			e.mu.Unlock()
		}
	}()
}

// Rotation is already persisted by the core. Never forward account secrets to
// Wails events, diagnostics, profile JSON or notification text.
func (e *Engine) OnVKCookiesUpdated(string) {}
