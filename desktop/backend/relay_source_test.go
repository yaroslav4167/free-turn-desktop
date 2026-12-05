package backend

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/samosvalishe/free-turn-proxy/mobile"
)

const demoWorkspace = "https://calls.myteam.mail.ru/join/Synthetic_Workspace-1"
const demoVK = "https://vk.ru/call/join/SyntheticVK"

func TestRelaySelectionPreservesBothSetsAcrossSaveReloadAndTransfer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}
	s := DefaultServer()
	s.Name, s.Peer, s.ObfProfile, s.ClientID = "synthetic", "198.51.100.10:56000", "none", strings.Repeat("a", 32)
	s.VKLinks = []string{demoVK}
	s = s.SelectRelaySource("workspace")
	if len(s.VKLinks) != 0 || s.OtherRelayLinks[0] != demoVK {
		t.Fatal("VK links not retained")
	}
	s.VKLinks = []string{demoWorkspace}
	s, err = store.Save(s)
	if err != nil {
		t.Fatal(err)
	}
	store, err = NewStore()
	if err != nil {
		t.Fatal(err)
	}
	s, _ = store.Get(s.ID)
	if s.Provider != "workspace" || s.RelaySource != "workspace" || s.OtherRelayLinks[0] != demoVK {
		t.Fatal("source lost on reload")
	}
	if verr := mobile.ValidateConfig(mustCoreConfig(t, s)); verr != "" {
		t.Fatal(verr)
	}
	raw, err := store.ExportProfile(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := store.ImportProfiles(raw)
	if err != nil {
		t.Fatal(err)
	}
	vk := imported[0].SelectRelaySource("vk")
	if vk.VKLinks[0] != demoVK || vk.OtherRelayLinks[0] != demoWorkspace || vk.Peer != s.Peer || vk.ClientID != s.ClientID {
		t.Fatal("source switch damaged profile")
	}
	ws := vk.SelectRelaySource("workspace")
	if ws.VKLinks[0] != demoWorkspace {
		t.Fatal("Workspace links lost")
	}
	copy := store.List()
	copy[0].OtherRelayLinks[0] = "mutated"
	stored, _ := store.Get(s.ID)
	if stored.OtherRelayLinks[0] != demoVK {
		t.Fatal("inactive link slice aliased")
	}
}

func mustCoreConfig(t *testing.T, s Server) string {
	t.Helper()
	cfg, err := s.ToCoreConfig().JSON()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestWorkspaceMigrationAndMixedLinks(t *testing.T) {
	legacy := DefaultServer()
	legacy.VKLinks = []string{demoWorkspace}
	normalizeServer(&legacy)
	if legacy.Provider != "workspace" || legacy.RelaySource != "workspace" {
		t.Fatal("legacy Workspace profile still requires VK")
	}
	for _, s := range []Server{
		{Provider: "vk", RelaySource: "vk", VKLinks: []string{demoWorkspace}},
		{Provider: "workspace", VKLinks: []string{demoVK}},
		{Provider: "vk", VKLinks: []string{demoVK, demoWorkspace}},
		{Provider: "workspace", VKLinks: []string{"https://calls.myteam.mail.ru.evil.test/join/synthetic"}},
	} {
		if s.ValidateRelaySource() == nil {
			t.Fatal("invalid source/link combination accepted")
		}
	}
	if (Server{Provider: "direct", VKLinks: []string{demoWorkspace, demoVK}}).ValidateRelaySource() != nil {
		t.Fatal("direct incorrectly needs call links")
	}
}

func TestWorkspaceGuestLinkPreservesSourceAndOnlyActiveInvite(t *testing.T) {
	s := DefaultServer()
	s.Provider, s.RelaySource, s.Peer, s.ObfProfile = "workspace", "workspace", "198.51.100.10:56000", "none"
	s.VKLinks, s.OtherRelayLinks = []string{demoWorkspace}, []string{demoVK}
	for _, include := range []bool{false, true} {
		raw, err := s.GuestLink(GuestLinkInput{ClientID: strings.Repeat("b", 32), IncludeVK: include})
		if err != nil {
			t.Fatal(err)
		}
		link, err := ParseShareLink(raw)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(raw, linkScheme))
		if err != nil {
			t.Fatal(err)
		}
		var wire linkPayload
		if err := json.Unmarshal(payload, &wire); err != nil {
			t.Fatal(err)
		}
		if wire.Provider != "vk" || wire.RelaySource != "workspace" {
			t.Fatal("guest link would be rejected by Android or lose desktop source")
		}
		if link.Provider != "workspace" || (include && link.VKLink != demoWorkspace) || (!include && link.VKLink != "") {
			t.Fatal("guest source or link lost")
		}
		merged := link.ApplyTo(DefaultServer())
		if merged.RelayProvider() != "workspace" {
			t.Fatal("import would request VK sign-in")
		}
		b, _ := json.Marshal(link)
		if strings.Contains(string(b), demoVK) {
			t.Fatal("inactive link leaked into guest share")
		}
		updated, err := UpdateGuestShareVKLink(raw, demoWorkspace)
		if err != nil || updated.Provider != "workspace" {
			t.Fatal("edited guest link lost its provider", err)
		}
	}
}

func TestWorkspaceDoesNotInvokeVKPresenterOrDisconnectOnVKLogout(t *testing.T) {
	e := &Engine{activeProvider: "workspace", planGeneration: 12, captchaURL: "local-only"}
	e.authPresenter = func(context.Context) (string, string, error) {
		t.Error("Workspace requested VK login")
		return "", "", nil
	}
	e.DisconnectVK()
	e.OnVKAuthRequired()
	if e.planGeneration != 12 || e.activeProvider != "workspace" || e.captchaURL != "local-only" || e.authRequired {
		t.Fatal("optional VK management changed Workspace")
	}
}

func TestLateVKLogoutDoesNotStopANewerWorkspacePlan(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	e := &Engine{activeProvider: "vk", planProvider: "vk", planCancel: cancel}
	e.connectMu.Lock()
	done := make(chan struct{})
	go func() { e.DisconnectVK(); close(done) }()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("VK preparation was not cancelled before waiting")
	}
	e.mu.Lock()
	e.activeProvider, e.planProvider = "workspace", "workspace"
	e.mu.Unlock()
	e.connectMu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("logout stuck")
	}
	if e.activeProvider != "workspace" {
		t.Fatal("late logout stopped the new source")
	}
}
