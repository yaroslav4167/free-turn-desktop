package main

import (
	"errors"

	"github.com/samosvalishe/free-turn-proxy/desktop/locale"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
	"github.com/samosvalishe/free-turn-proxy/mobile"
)

// CreateVKCall returns only the invite explicitly requested by the user.
// Raw native errors, cookies and tokens must never cross the Wails bridge.
func (a *App) CreateVKCall() (string, error) {
	if a.ctx == nil {
		return "", errors.New("application is not ready")
	}
	link, err := mobile.CreateVKCall()
	if err == nil {
		return link, nil
	}
	switch {
	case errors.Is(err, vk.ErrSessionRequired), errors.Is(err, vk.ErrSessionExpired):
		return "", errors.New(locale.Text("Войдите в VK заново, чтобы создавать звонки.", "Sign in to VK again to create calls."))
	case errors.Is(err, vk.ErrCallPermission):
		return "", errors.New(locale.Text("VK не разрешил создание звонка для этой сессии.", "VK did not permit call creation for this session."))
	case errors.Is(err, vk.ErrCallCaptcha):
		return "", errors.New(locale.Text("VK требует captcha. Откройте VK Звонки в браузере и создайте ссылку вручную.", "VK requires captcha. Open VK Calls in a browser and create the link manually."))
	case errors.Is(err, vk.ErrRateLimit):
		return "", errors.New(locale.Text("VK ограничил запросы или создание уже выполняется. Повторите позже.", "VK rate limit reached or creation is already running. Try later."))
	default:
		return "", errors.New(locale.Text("Не удалось получить ссылку. Звонок мог быть создан; проверьте VK Звонки перед повтором.", "Could not obtain the link. A call may have been created; check VK Calls before retrying."))
	}
}
