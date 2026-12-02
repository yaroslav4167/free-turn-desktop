package backend

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/mobile"
)

func TestCoreV5ShareLinkPreservesBondPacingAndFingerprint(t *testing.T) {
	link := ShareLink{Provider: "vk", Peer: "198.51.100.1:56000", Mode: "tcp", Bond: true,
		ObfProfile: "rtpopus3", ObfKey: strings.Repeat("01", 32), ObfTimingMs: 10,
		ClientID: strings.Repeat("a", 32), VKLink: "https://vk.ru/call/join/synthetic",
		Fingerprint: strings.Repeat("b", 64)}
	raw, err := link.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := ParseShareLink(raw)
	if err != nil {
		t.Fatal(err)
	}
	srv := decoded.ApplyTo(DefaultServer())
	if !srv.Bond || srv.ObfTimingMs != 10 || srv.DTLSFingerprint != link.Fingerprint {
		t.Fatal("v5 connection options lost")
	}
	srv.ConnMode = ConnModeRelay
	cfg, err := srv.ToCoreConfig().JSON()
	if err != nil {
		t.Fatal(err)
	}
	if err := mobile.ValidateConfig(cfg); err != "" {
		t.Fatal("desktop schema is incompatible with core v5:", err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(cfg), &doc); err != nil {
		t.Fatal(err)
	}
	if _, exists := doc["vk"].(map[string]any)["manualCaptcha"]; exists {
		t.Fatal("obsolete anonymous captcha option sent to v5")
	}
	if doc["proxy"].(map[string]any)["bond"] != true {
		t.Fatal("TCP bond option dropped")
	}
}
