package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/samosvalishe/free-turn-proxy/desktop/captchaview"
	"github.com/samosvalishe/free-turn-proxy/desktop/locale"
	"github.com/samosvalishe/free-turn-proxy/internal/client/dnsdial"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
	"github.com/samosvalishe/free-turn-proxy/mobile"
)

// Presentation metadata only. Cookies, tokens and password never enter Wails
// responses, profile exports, localStorage, diagnostics or notification text.
type VKAccount struct {
	photoPending bool
	Active       bool   `json:"active"`
	Busy         bool   `json:"busy"`
	DisplayName  string `json:"displayName"`
	ScreenName   string `json:"screenName"`
	UserID       int64  `json:"userId"`
	Avatar       string `json:"avatar"`
	Error        string `json:"error"`
}

type vkLoginTask struct {
	cancel    context.CancelFunc
	commands  chan string
	errorText string
	manual    bool
}

func (a *App) vkProfilePath() string {
	return filepath.Join(a.store.StateDir(), "vk-account.json")
}

func (a *App) cancelVKLogin() {
	a.vkMu.Lock()
	defer a.vkMu.Unlock()
	a.vkRevision++
	if a.vkLogin != nil {
		a.vkLogin.cancel()
		a.vkLogin = nil
	}
}

func (a *App) VKAccount() VKAccount {
	a.vkMu.Lock()
	defer a.vkMu.Unlock()
	if a.vkProfile == nil {
		a.vkProfile = &VKAccount{}
		if b, err := os.ReadFile(a.vkProfilePath()); err == nil && len(b) <= 2<<20 {
			_ = json.Unmarshal(b, a.vkProfile)
			a.vkProfile.photoPending = a.vkProfile.Avatar == ""
		}
	}
	result := *a.vkProfile
	result.Active = mobile.HasVKSession()
	if !result.Active {
		result.DisplayName, result.ScreenName, result.Avatar, result.UserID = "", "", "", 0
	}
	result.Busy = a.vkLogin != nil
	if a.vkLogin != nil {
		result.Error = a.vkLogin.errorText
	}
	if result.Active && !result.Busy && missingVKProfile(result) && !a.vkProfileRefreshing &&
		a.ctx != nil && a.ctx.Err() == nil && !time.Now().Before(a.vkProfileRetryAt) {
		a.vkProfileRefreshing = true
		a.vkProfileRetryAt = time.Now().Add(time.Minute)
		revision, userID := a.vkRevision, result.UserID
		go a.refreshVKProfile(revision, userID)
	}
	return result
}

func missingVKProfile(p VKAccount) bool {
	return p.UserID > 0 && (p.photoPending || p.DisplayName == "" || p.DisplayName == fmt.Sprintf("id%d", p.UserID))
}

func (a *App) refreshVKProfile(revision uint64, userID int64) {
	defer func() {
		a.vkMu.Lock()
		a.vkProfileRefreshing = false
		a.vkMu.Unlock()
	}()
	p, err := mobile.RefreshVKProfile()
	if err != nil || p == nil || p.UserID != userID || missingVKProfile(VKAccount{UserID: p.UserID, DisplayName: p.DisplayName}) {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	avatar := fetchVKAvatar(ctx, p.PhotoURL)
	a.applyVKProfileRefresh(revision, userID, VKAccount{UserID: p.UserID, DisplayName: p.DisplayName, ScreenName: p.ScreenName, Avatar: avatar,
		photoPending: p.PhotoURL != "" && avatar == ""})
}

func (a *App) applyVKProfileRefresh(revision uint64, userID int64, profile VKAccount) {
	a.vkMu.Lock()
	defer a.vkMu.Unlock()
	if a.ctx == nil || a.ctx.Err() != nil || a.vkRevision != revision || a.vkLogin != nil ||
		a.vkProfile == nil || a.vkProfile.UserID != userID || profile.UserID != userID || !mobile.HasVKSession() {
		return
	}
	a.vkProfile = &profile
	b, _ := json.Marshal(a.vkProfile)
	_ = writePrivateFile(a.vkProfilePath(), b)
}

// The sign-in action is independent of connecting. The main page shows it below
// the power button until an account is present, matching the Android client.
func (a *App) OpenVKLogin() error {
	a.vkMu.Lock()
	if task := a.vkLogin; task != nil {
		if task.manual {
			a.vkMu.Unlock()
			return errors.New(locale.Text("Дождитесь проверки cookies.", "Wait for cookie verification to finish."))
		}
		select {
		case task.commands <- "focus":
		default:
		}
		a.vkMu.Unlock()
		return nil
	}
	a.vkMu.Unlock()
	// The core-triggered flow already owns the pending reconnect.
	if a.engine.Status().AuthRequired {
		return nil
	}
	a.engine.DisconnectVK()
	ctx := a.ctx
	if ctx == nil {
		return errors.New("application is not ready")
	}
	_, _, err := a.loginVK(ctx)
	if errors.Is(err, context.Canceled) {
		return nil // Closing login is not logout: the previous account is retained.
	}
	return err
}

func (a *App) loginVK(parent context.Context) (string, string, error) {
	a.vkMu.Lock()
	if a.vkLogin != nil {
		a.vkMu.Unlock()
		return "", "", errors.New("VK sign-in is already open")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	task := &vkLoginTask{cancel: cancel, commands: make(chan string, 8)}
	a.vkRevision++
	revision := a.vkRevision
	a.vkLogin = task
	a.vkMu.Unlock()
	defer func() {
		cancel()
		a.vkMu.Lock()
		if a.vkLogin == task {
			a.vkLogin = nil
		}
		a.vkMu.Unlock()
	}()

	var profile vk.UserProfile
	var avatar string
	session, err := captchaview.Login(ctx, captchaview.Labels{
		LoadError: locale.Text("Не удалось загрузить страницу. Проверьте интернет и нажмите «Перезагрузить».", "Could not load the page. Check your connection and select Reload."),
		Title:     locale.Text("FreeTurn · Вход в VK", "FreeTurn · VK sign-in"),
		Reload:    locale.Text("Перезагрузить", "Reload"),
		External:  locale.Text("Продолжить", "Continue"),
		Error:     locale.Text("Не удалось подтвердить вход. Завершите авторизацию в VK и нажмите «Продолжить». Если вход выполнен, проверьте интернет и повторите попытку.", "Could not verify sign-in. Complete VK login and select Continue. If already signed in, check your internet connection and try again."),
	}, task.commands, func(ctx context.Context, s captchaview.VKSession) (captchaview.VKSession, error) {
		checkCtx, stop := context.WithTimeout(ctx, 25*time.Second)
		defer stop()
		verified, info, checkErr := vk.VerifySession(checkCtx, dnsdial.AppDialer("auto"), s.Cookies, s.UserAgent)
		if checkErr != nil {
			a.vkMu.Lock()
			if a.vkLogin == task {
				task.errorText = locale.Text("Не удалось подтвердить вход. Завершите авторизацию в окне VK и повторите попытку.", "Could not verify sign-in. Complete VK login and try again.")
			}
			a.vkMu.Unlock()
			return captchaview.VKSession{}, errors.New("VK sign-in verification failed")
		}
		profile = info
		a.vkMu.Lock()
		if a.vkLogin == task {
			task.errorText = ""
		}
		a.vkMu.Unlock()
		avatar = fetchVKAvatar(checkCtx, info.PhotoURL)
		return captchaview.VKSession{Cookies: verified.Cookies, UserAgent: verified.UserAgent}, nil
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "", "", context.Canceled
		}
		return "", "", errors.New(locale.Text("Вход в VK не завершён.", "VK sign-in was not completed."))
	}
	if err := a.saveVKLogin(ctx, task, revision, vk.SessionData{Cookies: session.Cookies, UserAgent: session.UserAgent}, profile, avatar); err != nil {
		return "", "", err
	}
	return session.Cookies, session.UserAgent, nil
}

// Cookies are accepted only from an explicit settings dialog. They are never
// returned over Wails or included in errors, logs, events or profile exports.
func (a *App) ImportVKCookies(raw string) error {
	return a.importVKCookies(raw, func(ctx context.Context, data vk.SessionData) (vk.SessionData, vk.UserProfile, error) {
		return vk.VerifySession(ctx, dnsdial.AppDialer("auto"), data.Cookies, data.UserAgent)
	})
}

func parseManualVKCookies(raw string) (vk.SessionData, error) {
	if len(raw) > 64*1024 {
		return vk.SessionData{}, errors.New("invalid cookie input")
	}
	data, err := vk.ParseSessionInput(raw)
	if err != nil || len(data.Cookies) > 48*1024 || len(data.UserAgent) > 2048 || strings.ContainsAny(data.Cookies+data.UserAgent, "\r\n\x00") {
		return vk.SessionData{}, errors.New("invalid cookie input")
	}
	return data, nil
}

func (a *App) importVKCookies(raw string, verify func(context.Context, vk.SessionData) (vk.SessionData, vk.UserProfile, error)) error {
	data, err := parseManualVKCookies(raw)
	if err != nil {
		return errors.New(locale.Text("Вставьте строку Cookie или содержимое vk_session.json.", "Paste a Cookie header or the contents of vk_session.json."))
	}
	if a.ctx == nil {
		return errors.New("application is not ready")
	}
	a.vkMu.Lock()
	if a.vkLogin != nil {
		a.vkMu.Unlock()
		return errors.New(locale.Text("Сначала завершите текущий вход в VK.", "Finish the current VK sign-in first."))
	}
	ctx, cancel := context.WithTimeout(a.ctx, 35*time.Second)
	task := &vkLoginTask{cancel: cancel, manual: true}
	a.vkRevision++
	revision := a.vkRevision
	a.vkLogin = task
	a.vkMu.Unlock()
	defer func() {
		cancel()
		a.vkMu.Lock()
		if a.vkLogin == task {
			a.vkLogin = nil
		}
		a.vkMu.Unlock()
	}()
	// As with native sign-in, a failed tunnel must not capture verification.
	// The settings dialog warns before the explicit Verify action.
	a.engine.DisconnectVK()
	verified, profile, err := verify(ctx, data)
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil // Cancellation preserves the previous session and metadata.
		}
		return errors.New(locale.Text("Проверка заняла слишком много времени. Проверьте интернет и повторите.", "Verification timed out. Check your internet connection and try again."))
	}
	if err != nil {
		if errors.Is(err, vk.ErrSessionExpired) || errors.Is(err, vk.ErrSessionRequired) {
			return errors.New(locale.Text("Cookies недействительны или истекли. Скопируйте их после входа в VK.", "Cookies are invalid or expired. Copy them after signing in to VK."))
		}
		return errors.New(locale.Text("Не удалось проверить cookies. Проверьте интернет и повторите.", "Could not verify cookies. Check your internet connection and try again."))
	}
	avatar := fetchVKAvatar(ctx, profile.PhotoURL)
	err = a.saveVKLogin(ctx, task, revision, verified, profile, avatar)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func (a *App) saveVKLogin(ctx context.Context, task *vkLoginTask, revision uint64, session vk.SessionData, profile vk.UserProfile, avatar string) error {
	a.vkMu.Lock()
	defer a.vkMu.Unlock()
	if ctx.Err() != nil || a.vkRevision != revision || a.vkLogin != task {
		return context.Canceled
	}
	if err := mobile.SetVKSession(session.Cookies, session.UserAgent); err != nil {
		return errors.New(locale.Text("Не удалось сохранить сессию VK.", "Could not save the VK session."))
	}
	a.vkProfile = &VKAccount{DisplayName: profile.DisplayName, ScreenName: profile.ScreenName, UserID: profile.UserID, Avatar: avatar,
		photoPending: profile.PhotoURL != "" && avatar == ""}
	a.vkProfileRetryAt = time.Time{}
	b, _ := json.Marshal(a.vkProfile)
	_ = writePrivateFile(a.vkProfilePath(), b)
	return nil
}

// UI asks for confirmation before this action. As on Android, signing out also
// stops the current connection and invalidates late login completions.
func (a *App) ClearVKSession() error {
	a.vkMu.Lock()
	a.vkRevision++
	if a.vkLogin != nil {
		a.vkLogin.cancel()
		a.vkLogin = nil
	}
	a.vkMu.Unlock()
	a.engine.DisconnectVK()
	a.vkMu.Lock()
	defer a.vkMu.Unlock()
	if err := mobile.ClearVKSession(); err != nil {
		return errors.New(locale.Text("Не удалось удалить сессию VK.", "Could not remove the VK session."))
	}
	a.vkProfile = &VKAccount{}
	if err := os.Remove(a.vkProfilePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New(locale.Text("Не удалось удалить данные профиля VK.", "Could not remove VK profile details."))
	}
	return nil
}

func validVKAvatarURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, domain := range []string{"userapi.com", "vkuserphoto.ru", "vk.com", "vk.ru", "vk.me", "vk-cdn.net"} {
		if h == domain || strings.HasSuffix(h, "."+domain) {
			return true
		}
	}
	return false
}

func fetchVKAvatar(ctx context.Context, raw string) string {
	if !validVKAvatarURL(raw) {
		return ""
	}
	dialer := dnsdial.AppDialer("auto")
	transport := &http.Transport{DialContext: dialer.DialContext}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 || !validVKAvatarURL(req.URL.String()) {
			return errors.New("invalid avatar redirect")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return ""
	}
	// No account credentials, referer or page-provided headers on CDN requests.
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return ""
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 1024 || config.Height > 1024 {
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil || out.Len() > 1<<20 {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}
