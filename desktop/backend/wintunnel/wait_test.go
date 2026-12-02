//go:build linux || windows || darwin

package wintunnel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/samosvalishe/free-turn-proxy/mobile"
)

func TestConnectionWaitHonorsCancellationBeforeReadingCore(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := waitForConnection(time.Minute, func() *mobile.Snapshot { t.Fatal("read core after cancellation"); return nil },
		time.Now, func(time.Duration) { t.Fatal("slept after cancellation") }, ctx.Err)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestWaitForConnectionReleasesHostForAuth(t *testing.T) {
	now := time.Unix(1, 0)
	attempt := 0
	err := waitForConnection(time.Second, func() *mobile.Snapshot {
		attempt++
		state := mobile.StateAuthRequired
		if attempt > 5 {
			state = mobile.StateConnecting
		}
		if attempt > 7 {
			state = mobile.StateConnected
		}
		return &mobile.Snapshot{State: state}
	}, func() time.Time { return now }, func(delay time.Duration) { now = now.Add(delay) })
	if !errors.Is(err, ErrVKAuthRequired) || attempt != 1 {
		t.Fatalf("host could not release VPN routes for login: %v; attempts=%d", err, attempt)
	}
}

func TestWaitForConnectionTimeout(t *testing.T) {
	now := time.Unix(1, 0)
	err := waitForConnection(time.Second, func() *mobile.Snapshot {
		return &mobile.Snapshot{State: mobile.StateConnecting}
	}, func() time.Time { return now }, func(delay time.Duration) { now = now.Add(delay) })
	if err == nil || !strings.Contains(err.Error(), "within 1s") {
		t.Fatalf("unexpected timeout: %v", err)
	}
}

func TestWaitForConnectionStopsOnFailure(t *testing.T) {
	for _, state := range []string{mobile.StateIdle, mobile.StateError} {
		t.Run(state, func(t *testing.T) {
			err := waitForConnection(time.Minute, func() *mobile.Snapshot {
				return &mobile.Snapshot{State: state, ErrMsg: "TURN unavailable"}
			}, time.Now, func(time.Duration) { t.Fatal("waited after failure") })
			if err == nil {
				t.Fatal("expected connection failure")
			}
		})
	}
}
