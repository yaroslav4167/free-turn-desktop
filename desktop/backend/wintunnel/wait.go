//go:build linux || windows || darwin

package wintunnel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/samosvalishe/free-turn-proxy/mobile"
)

// The platform wrapper must not abort before the core's own deadline expires.
const connectTimeout = 75 * time.Second

func waitConnected(timeout time.Duration) error {
	return waitForConnection(timeout, mobile.GetState, time.Now, time.Sleep)
}

func waitConnectedWithContext(ctx context.Context, timeout time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return waitForConnection(timeout, mobile.GetState, time.Now, time.Sleep, ctx.Err)
}

// Return control to the host for login. The host releases the TUN routes before
// opening its isolated WebView, then retries connection with verified cookies.
func waitForConnection(timeout time.Duration, state func() *mobile.Snapshot, now func() time.Time, sleep func(time.Duration), cancelled ...func() error) error {
	deadline := now().Add(timeout)
	for {
		for _, check := range cancelled {
			if err := check(); err != nil {
				return err
			}
		}
		snapshot := state()
		switch snapshot.State {
		case mobile.StateConnected:
			return nil
		case mobile.StateError:
			return fmt.Errorf("VPN session failed: %s", snapshot.ErrMsg)
		case mobile.StateIdle:
			return errors.New("VPN session stopped before connecting")
		case mobile.StateAuthRequired:
			return ErrVKAuthRequired
		}
		if !now().Before(deadline) {
			return fmt.Errorf("VPN did not connect within %s", timeout)
		}
		sleep(300 * time.Millisecond)
	}
}
