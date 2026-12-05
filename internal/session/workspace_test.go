package session

import (
	"net"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/internal/config"
	"github.com/samosvalishe/free-turn-proxy/internal/logx"
)

func TestWorkspaceBuildsGuestProvidersWithoutVKAccount(t *testing.T) {
	for _, links := range [][]string{
		{"https://calls.myteam.mail.ru/join/SyntheticOne"},
		{"https://calls.myteam.mail.ru/join/SyntheticOne", "https://calls.myteam.mail.ru/join/SyntheticTwo"},
	} {
		cfg := &config.Client{Provider: config.ProviderOpts{Name: config.ProviderWorkspace}, VK: config.VKOpts{Links: links}, TURN: config.TURNOpts{N: 12}}
		p, account, err := buildProvider(cfg, net.Dialer{}, nil, logx.Nop(), 12*len(links))
		if err != nil || account != nil || p == nil {
			t.Fatal("guest provider created a VK account", err)
		}
		if closer, ok := p.(interface{ Close() }); ok {
			closer.Close()
		}
		s, err := New(cfg, Deps{})
		if err != nil || s.Snapshot().Total != 12*len(links) {
			t.Fatal("Workspace stream count differs from link count", err)
		}
	}
}
