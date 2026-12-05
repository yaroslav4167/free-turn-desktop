package backend

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/samosvalishe/free-turn-proxy/desktop/backend/notify"
	"github.com/samosvalishe/free-turn-proxy/desktop/backend/routing"
	"github.com/samosvalishe/free-turn-proxy/desktop/backend/wintunnel"
	"github.com/samosvalishe/free-turn-proxy/mobile"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Status is a UI-friendly snapshot of the running (or last) session.
type Status struct {
	Provider     string `json:"provider"`
	AuthRequired bool   `json:"authRequired"`
	State        string `json:"state"` // idle | connecting | connected | captcha | error
	Streams      int    `json:"streams"`
	Total        int    `json:"total"`
	ErrMsg       string `json:"errMsg"`
	TxRate       int64  `json:"txRate"`
	RxRate       int64  `json:"rxRate"`
	TxTotal      int64  `json:"txTotal"`
	RxTotal      int64  `json:"rxTotal"`
	ServerID     string `json:"serverId"`
	CaptchaURL   string `json:"captchaUrl"`
}

// LogLine is pushed to the frontend over the "core:log" event as the session runs.
type LogLine struct {
	Level string `json:"level"`
	Msg   string `json:"msg"`
	AtMs  int64  `json:"atMs"`
}

const (
	eventLog     = "core:log"
	eventState   = "core:state"
	eventStats   = "core:stats"
	eventCaptcha = "core:captcha"
)

// Engine drives the in-process free-turn-proxy core (github.com/.../mobile) and
// bridges its callbacks to Wails frontend events. Only one session can run at a
// time - that mirrors the core's own single "current session" model.
type Engine struct {
	connectMu     sync.Mutex
	authRequired  bool
	authError     string
	authCancel    context.CancelFunc
	authPresenter func(context.Context) (string, string, error)
	ctx           context.Context
	store         *Store

	mu                           sync.Mutex
	serverID                     string
	activeProvider               string
	planProvider                 string
	traffic                      trafficMeter
	planCancel                   context.CancelFunc
	captchaURL                   string
	captchaPresenter             func(string)
	pingCancel                   context.CancelFunc
	pingGeneration               uint64
	planGeneration               uint64
	preparing, preparationFailed bool
	diagnosticEvents             []DiagnosticEvent
	progressStage                string
	progressServerID             string
}

func NewEngine(store *Store) *Engine {
	e := &Engine{store: store}
	mobile.SetStateDir(store.StateDir())
	mobile.SetEventSink(e)
	return e
}

func (e *Engine) SetContext(ctx context.Context) {
	e.ctx = ctx
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				wailsruntime.EventsEmit(ctx, eventStats, e.Status())
			}
		}
	}()
}

func (e *Engine) Connect(srv Server) (err error) {
	return e.connect(srv, nil)
}

func (e *Engine) connect(srv Server, expected *uint64) (err error) {
	e.connectMu.Lock()
	defer e.connectMu.Unlock()
	e.mu.Lock()
	if expected != nil && *expected != e.planGeneration {
		e.mu.Unlock()
		return context.Canceled
	}
	if e.authCancel != nil {
		e.authCancel()
		e.authCancel = nil
	}
	e.authRequired, e.authError = false, ""
	if e.planCancel != nil {
		e.planCancel()
	}
	ctx := e.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	e.planCancel = cancel
	e.planGeneration++
	generation := e.planGeneration
	e.preparing, e.preparationFailed = true, false
	e.planProvider = srv.RelayProvider()
	e.progressStage, e.progressServerID = "validation", srv.ID
	e.mu.Unlock()
	defer func() { cancel(); e.finishConnectPlan(generation, err) }()
	if srv.Peer == "" {
		return errors.New("peer is required")
	}
	if err := srv.ValidateRelaySource(); err != nil {
		return err
	}
	vpn := srv.ConnMode == ConnModeVPN
	if vpn && srv.WgClientConf == "" {
		return errors.New("VPN mode needs a WireGuard config - none saved on this server")
	}
	cfg, err := srv.ToCoreConfig().JSON()
	if err != nil {
		return err
	}
	if verr := mobile.ValidateConfig(cfg); verr != "" {
		return errors.New(verr)
	}
	var routeOverride string
	var exclusions []string
	if vpn {
		e.setProgress(generation, "dns")
		resolver := newPreflightResolver(srv)
		exclusions, err = resolveExclusions(ctx, srv, resolver)
		if err != nil {
			return fmt.Errorf("VPN endpoints: %w", err)
		}
		exclusions = routeExclusions(runtime.GOOS, exclusions)
		params, parseErr := mobile.ParseTunnelConfig(srv.WgClientConf, DefaultTunnelMTU)
		if parseErr != nil {
			return parseErr
		}
		e.setProgress(generation, "routing-lists")
		if srv.RouteLocalNetworks {
			routeOverride, err = routing.Build(ctx, params.AllowedIPs, params.DNS, srv.RoutingLists, resolver, exclusions...)
		} else {
			local, localErr := routing.LocalBypassPrefixes(ctx)
			if localErr != nil {
				return localErr
			}
			routeOverride, err = routing.BuildWithBypass(ctx, params.AllowedIPs, params.DNS, srv.RoutingLists, resolver, local, exclusions...)
		}
		if err != nil {
			return fmt.Errorf("списки маршрутизации VPN: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// Unconditionally clear whatever might already be running, including a
	// half-failed previous attempt (e.g. the adapter came up but the tunnel
	// handshake didn't) that would otherwise block every further Connect with
	// "already running"/"already connected" and leave no way back except
	// force-stop. Stop/Disconnect are safe no-ops when nothing is up.
	e.forceStop()

	e.mu.Lock()
	e.serverID = srv.ID
	e.activeProvider = srv.RelayProvider()
	e.traffic = trafficMeter{}
	e.mu.Unlock()

	if vpn {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := wintunnel.ConnectWithOptions(cfg, srv.WgClientConf, DefaultTunnelMTU, wintunnel.ConnectionOptions{Context: ctx, Routes: routeOverride, BypassLocalNetworks: !srv.RouteLocalNetworks}, func(stage string) { e.setProgress(generation, stage) }, exclusions...)
		if errors.Is(err, wintunnel.ErrVKAuthRequired) {
			return nil
		}
		return err
	}
	e.setProgress(generation, "relay")
	return mobile.Start(cfg)
}

func (e *Engine) Disconnect() {
	e.mu.Lock()
	if e.authCancel != nil {
		e.authCancel()
		e.authCancel = nil
	}
	e.authRequired, e.authError = false, ""
	e.planGeneration++
	e.preparing, e.preparationFailed = false, false
	e.activeProvider, e.planProvider = "", ""
	e.progressStage, e.progressServerID = "", ""
	if e.planCancel != nil {
		e.planCancel()
		e.planCancel = nil
	}
	e.mu.Unlock()
	e.forceStop()
}

// Changing the optional VK account must not stop Workspace/direct sessions.
// Cancel a VK preparation before waiting for connectMu; recheck after acquiring
// it so a newer Workspace connection is never torn down by an old logout.
func (e *Engine) DisconnectVK() {
	e.mu.Lock()
	if e.activeProvider != "vk" && e.planProvider != "vk" {
		e.mu.Unlock()
		return
	}
	if e.planProvider == "vk" && e.planCancel != nil {
		e.planCancel()
	}
	if e.activeProvider == "vk" && e.authCancel != nil {
		e.authCancel()
	}
	e.mu.Unlock()
	e.connectMu.Lock()
	defer e.connectMu.Unlock()
	e.mu.Lock()
	stop := e.activeProvider == "vk" || e.planProvider == "vk"
	e.mu.Unlock()
	if stop {
		e.Disconnect()
	}
}

func (e *Engine) finishConnectPlan(generation uint64, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if generation != e.planGeneration {
		return
	}
	e.preparing = false
	e.planProvider = ""
	e.progressStage = ""
	e.preparationFailed = err != nil && !errors.Is(err, context.Canceled)
}

type ConnectionProgress struct {
	Stage    string `json:"stage"`
	ServerID string `json:"serverId"`
}

func (e *Engine) setProgress(generation uint64, stage string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if generation == e.planGeneration && e.preparing {
		e.progressStage = stage
	}
}

func (e *Engine) ConnectionProgress() ConnectionProgress {
	e.mu.Lock()
	defer e.mu.Unlock()
	stage := e.progressStage
	if e.authRequired {
		return ConnectionProgress{"auth", e.serverID}
	}
	snapshot := mobile.GetState()
	if e.captchaURL != "" && snapshot.State != mobile.StateIdle && snapshot.State != mobile.StateError {
		stage = "captcha"
	}
	if stage == "" && snapshot.State == mobile.StateConnecting {
		stage = "relay"
	}
	return ConnectionProgress{stage, e.progressServerID}
}

// This presentation-only snapshot also covers DNS/helper preparation, before
// the core can publish connecting. It does not alter the frontend wire schema.
func (e *Engine) TraySnapshot() (state string, streams, total int, captcha, preparing, failed bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	snapshot := mobile.GetState()
	if e.authRequired {
		return "auth_required", 0, snapshot.Total, true, false, false
	}
	if e.authError != "" {
		return "error", 0, 0, false, false, true
	}
	captcha = e.captchaURL != "" && snapshot.State != mobile.StateIdle && snapshot.State != mobile.StateError
	return snapshot.State, snapshot.Streams, snapshot.Total, captcha, e.preparing, e.preparationFailed
}

func (e *Engine) forceStop() {
	e.mu.Lock()
	e.captchaURL = ""
	presenter := e.captchaPresenter
	e.cancelPingLocked()
	e.mu.Unlock()
	if presenter != nil {
		presenter("")
	}
	mobile.Stop()
	wintunnel.Disconnect()
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	snap := mobile.GetState()
	provider := e.activeProvider
	if e.preparing {
		provider = e.planProvider
	}
	if e.authRequired {
		return Status{Provider: provider, State: "auth_required", AuthRequired: true, ServerID: e.serverID}
	}
	if e.authError != "" {
		return Status{Provider: provider, State: mobile.StateError, ErrMsg: e.authError, ServerID: e.serverID}
	}
	serverID := e.serverID
	txRate, rxRate := e.traffic.sample(snap.TxTotal, snap.RxTotal, time.Now())
	if snap.State == mobile.StateIdle || snap.State == mobile.StateError {
		e.traffic = trafficMeter{}
		txRate, rxRate = 0, 0
	}
	captchaURL := e.captchaURL
	if snap.State == mobile.StateIdle || snap.State == mobile.StateError {
		captchaURL = ""
	}
	return Status{
		Provider: provider,
		State:    snap.State, Streams: snap.Streams, Total: snap.Total, ErrMsg: snap.ErrMsg,
		TxRate: txRate, RxRate: rxRate, TxTotal: snap.TxTotal, RxTotal: snap.RxTotal,
		ServerID: serverID, CaptchaURL: captchaURL,
	}
}

// ConfigCommand returns the equivalent `client ...` CLI invocation for a profile,
// for users who want to sanity-check or copy it (mirrors the Android "command" screen).
func (e *Engine) ConfigCommand(srv Server) (string, error) {
	cfg, err := srv.ToCoreConfig().JSON()
	if err != nil {
		return "", err
	}
	args, err := mobile.ConfigToArgs(cfg)
	if err != nil {
		return "", err
	}
	return "client " + args, nil
}

// --- mobile.EventSink ---

func (e *Engine) OnState(state string, streams, total int, errMsg string) {
	e.mu.Lock()
	e.diagnosticEvents = append(e.diagnosticEvents, DiagnosticEvent{time.Now().UTC().Format(time.RFC3339), safeState(state), streams, total})
	if len(e.diagnosticEvents) > 100 {
		e.diagnosticEvents = e.diagnosticEvents[len(e.diagnosticEvents)-100:]
	}
	e.mu.Unlock()
	if state == mobile.StateIdle || state == mobile.StateError {
		e.mu.Lock()
		e.captchaURL = ""
		presenter := e.captchaPresenter
		e.cancelPingLocked()
		e.mu.Unlock()
		if presenter != nil {
			presenter("")
		}
	}
	if e.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(e.ctx, eventState, e.Status())
}

func (e *Engine) OnLog(level, msg string, unixMillis int64) {
	if e.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(e.ctx, eventLog, LogLine{Level: level, Msg: msg, AtMs: unixMillis})
}

func (e *Engine) SetCaptchaPresenter(presenter func(string)) {
	e.mu.Lock()
	e.captchaPresenter = presenter
	e.mu.Unlock()
}

func (e *Engine) OnCaptcha(url string, _ bool) {
	e.mu.Lock()
	e.captchaURL = url
	presenter := e.captchaPresenter
	e.mu.Unlock()
	if presenter != nil {
		presenter(url)
	}
	if e.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(e.ctx, eventCaptcha, url)
	// Persist in every snapshot and push immediately. Captcha can coexist with
	// connected streams, and a newly mounted frontend may miss the one-shot event.
	wailsruntime.EventsEmit(e.ctx, eventStats, e.Status())
	if url != "" && presenter == nil {
		go func() {
			_ = notify.ShowCaptchaNotification(url, func() {
				e.openCurrentCaptcha(url, func() { wailsruntime.BrowserOpenURL(e.ctx, url) })
			})
		}()
	}
}

func (e *Engine) openCurrentCaptcha(url string, open func()) {
	e.mu.Lock()
	current := url != "" && e.captchaURL == url
	e.mu.Unlock()
	if current && open != nil {
		open()
	}
}
