package workspace

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/samosvalishe/free-turn-proxy/internal/captchasolver"
	"github.com/samosvalishe/free-turn-proxy/internal/provider"
)

// Groups assigns each link's 1-based stream IDs to independent guest sessions.
// These are anonymous Workspace identities, never VK account cookie sessions.
type Groups struct {
	mu         sync.Mutex
	link       string
	dialer     net.Dialer
	udp        bool
	streams    int
	perSession int
	first      *Provider
	sessions   map[int]*Provider
	solver     captchasolver.Solver
	closed     bool
}

func NewGroups(link string, dialer net.Dialer, udp bool, streams, perSession int) (*Groups, error) {
	if streams < 1 {
		return nil, errors.New("Workspace needs at least one stream")
	}
	if perSession < 1 {
		perSession = 12
	}
	first, err := New(link, dialer, udp)
	if err != nil {
		return nil, err
	}
	return &Groups{
		link: link, dialer: dialer, udp: udp,
		streams: streams, perSession: perSession,
		first: first, sessions: map[int]*Provider{0: first},
	}, nil
}

func (g *Groups) sessionFor(streamID int) (*Provider, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, context.Canceled
	}
	if streamID < 1 || streamID > g.streams {
		return nil, errors.New("Workspace stream ID is outside the configured range")
	}
	index := (streamID - 1) / g.perSession
	if session := g.sessions[index]; session != nil {
		return session, nil
	}
	session, err := New(g.link, g.dialer, g.udp)
	if err != nil {
		return nil, err
	}
	session.SetCaptchaSolver(g.solver)
	g.sessions[index] = session
	return session, nil
}

func (g *Groups) GetCredentials(ctx context.Context, streamID int) (provider.Credentials, error) {
	if err := ctx.Err(); err != nil {
		return provider.Credentials{}, err
	}
	session, err := g.sessionFor(streamID)
	if err != nil {
		return provider.Credentials{}, err
	}
	return session.GetCredentials(ctx, streamID)
}

func (g *Groups) IsAuthError(err error) bool { return g.first.IsAuthError(err) }

func (g *Groups) HandleAuthError(streamID int) bool {
	session, err := g.sessionFor(streamID)
	return err == nil && session.HandleAuthError(streamID)
}

func (g *Groups) DropCredentials(streamID int) {
	if session, err := g.sessionFor(streamID); err == nil {
		session.DropCredentials(streamID)
	}
}

func (g *Groups) ResetErrors(streamID int) {
	if session, err := g.sessionFor(streamID); err == nil {
		session.ResetErrors(streamID)
	}
}

func (*Groups) BackoffUntilUnix() int64 { return 0 }

func (g *Groups) Name() string {
	return fmt.Sprintf("vk-workspace(groups=%d)", 1+(g.streams-1)/g.perSession)
}

func (g *Groups) SetCaptchaSolver(solver captchasolver.Solver) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.solver = solver
	for _, session := range g.sessions {
		session.SetCaptchaSolver(solver)
	}
}

func (g *Groups) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	for _, session := range g.sessions {
		session.Close()
	}
}
