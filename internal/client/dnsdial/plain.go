package dnsdial

import (
	"context"
	"net"
	"strings"
)

// NewPlainResolver snapshots the profile's servers without inheriting or
// changing the DNS configuration of an already running session.
func NewPlainResolver(servers []string) *net.Resolver {
	normalized := make([]string, 0, len(servers))
	for _, server := range servers {
		server = strings.TrimSpace(server)
		if server == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(server); err != nil {
			server = net.JoinHostPort(server, "53")
		}
		normalized = append(normalized, server)
	}
	if len(normalized) == 0 {
		normalized = []string{
			"77.88.8.8:53", "77.88.8.1:53",
			"8.8.8.8:53", "8.8.4.4:53",
			"1.1.1.1:53", "1.0.0.1:53",
		}
	}
	return newAppDialer(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return udpDNSDialServers(ctx, normalized)
	}).Resolver
}
