package wire

import (
	"bytes"
	"sync"
	"sync/atomic"
	"testing"
)

func TestAllRTPCodecsRejectAuthenticatedReplayAcrossDecodeAPIs(t *testing.T) {
	for _, profile := range []string{ProfileRTPOpus, ProfileRTPOpus2, ProfileRTPOpus3} {
		t.Run(profile, func(t *testing.T) {
			key := bytes.Repeat([]byte{0x42}, 32)
			client, err := NewClientCodec(profile, key)
			if err != nil {
				t.Fatal(err)
			}
			factory, err := serverCodecFactory(profile, key)
			if err != nil {
				t.Fatal(err)
			}
			server, err := factory()
			if err != nil {
				t.Fatal(err)
			}
			payload := []byte("synthetic replay test")
			packet := make([]byte, client.MaxWire(len(payload)))
			n, err := client.WrapInto(packet, payload)
			if err != nil {
				t.Fatal(err)
			}
			packet = packet[:n]
			tampered := append([]byte(nil), packet...)
			tampered[len(tampered)-1] ^= 1
			if _, err := server.UnwrapInPlace(tampered); err == nil {
				t.Fatal("unauthenticated packet accepted")
			}
			dst := make([]byte, len(payload))
			if n, err := server.Unwrap(packet, dst); err != nil || !bytes.Equal(dst[:n], payload) {
				t.Fatal("valid packet rejected after forgery", err)
			}
			if _, err := server.UnwrapInPlace(append([]byte(nil), packet...)); err == nil {
				t.Fatal("mixed-API replay accepted")
			}

			server, err = factory()
			if err != nil {
				t.Fatal(err)
			}
			var accepted atomic.Int32
			var wg sync.WaitGroup
			for range 20 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if _, err := server.Unwrap(packet, make([]byte, len(payload))); err == nil {
						accepted.Add(1)
					}
				}()
			}
			wg.Wait()
			if got := accepted.Load(); got != 1 {
				t.Fatalf("accepted %d concurrent copies", got)
			}
		})
	}
}
