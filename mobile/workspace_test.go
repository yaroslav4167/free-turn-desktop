package mobile

import (
	"testing"

	"github.com/samosvalishe/free-turn-proxy/internal/config"
)

func TestWorkspaceNeverBuildsOrLoadsVKAccount(t *testing.T) {
	cfg := &config.Client{Provider: config.ProviderOpts{Name: config.ProviderWorkspace}}
	acc, generation := buildMobileVKAccount(cfg, &sinkLogger{})
	if acc != nil || generation != 0 {
		t.Fatal("Workspace attempted to load VK account credentials")
	}
	if Version() != "5.1.0" {
		t.Fatal("embedded core version was not updated")
	}
}
