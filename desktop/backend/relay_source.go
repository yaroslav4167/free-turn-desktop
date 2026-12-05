package backend

import (
	"errors"
	"strings"

	"github.com/samosvalishe/free-turn-proxy/internal/provider/workspace"
)

// RelayProvider migrates old profiles that already contain Workspace invites.
// Explicit selections are authoritative; malformed/mixed links are not hidden.
func (s Server) RelayProvider() string {
	if s.Provider == "direct" {
		return "direct"
	}
	if s.RelaySource == "vk" || s.RelaySource == "workspace" {
		return s.RelaySource
	}
	if s.Provider == "workspace" {
		return "workspace"
	}
	if s.Provider != "" && s.Provider != "vk" {
		return s.Provider
	}
	links := cleanCallLinks(s.VKLinks)
	if len(links) > 0 {
		allWorkspace := true
		for _, link := range links {
			allWorkspace = allWorkspace && workspace.IsInvite(link)
		}
		if allWorkspace {
			return "workspace"
		}
	}
	return "vk"
}

func cleanCallLinks(links []string) []string {
	out := make([]string, 0, len(links))
	for _, link := range links {
		if link = strings.TrimSpace(link); link != "" {
			out = append(out, link)
		}
	}
	return out
}

func (s Server) ValidateRelaySource() error {
	provider := s.RelayProvider()
	if provider == "direct" {
		return nil
	}
	if provider != "vk" && provider != "workspace" {
		return errors.New("unknown TURN source")
	}
	for _, link := range cleanCallLinks(s.VKLinks) {
		if provider == "workspace" {
			if _, err := workspace.InviteCode(link); err != nil {
				return errors.New("Workspace needs an HTTPS guest link: calls.myteam.mail.ru/join/<code>")
			}
		} else if workspace.IsInvite(link) {
			return errors.New("Workspace link in VK Calls profile: select VK Workspace; do not mix sources")
		}
	}
	return nil
}

// SelectRelaySource preserves an inactive set exactly as Android preserves its
// otherRelayCallLink. VPN keys, endpoints and routing are never changed here.
func (s Server) SelectRelaySource(source string) Server {
	if source != "vk" && source != "workspace" {
		return s
	}
	if s.RelayProvider() != source {
		s.VKLinks, s.OtherRelayLinks = s.OtherRelayLinks, s.VKLinks
	}
	s.Provider, s.RelaySource = source, source
	return s
}
