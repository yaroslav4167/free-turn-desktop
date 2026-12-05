package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestGuestGroupsAllocateOncePerGroupAndInvalidateIndependently(t *testing.T) {
	g, err := NewGroups("https://calls.myteam.mail.ru/join/Synthetic", net.Dialer{}, true, 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	var starts [3]atomic.Int32
	for index := range 3 {
		p, err := g.sessionFor(index*5 + 1)
		if err != nil {
			t.Fatal(err)
		}
		p.client.Transport = challengeTransport(func(r *http.Request) (*http.Response, error) {
			var body string
			switch {
			case strings.HasSuffix(r.URL.Path, "auth/guest"):
				starts[index].Add(1)
				body = `{"status":{"code":20000},"results":{"token":"synthetic-guest","sn":"synthetic-id","ts":123}}`
			case strings.HasSuffix(r.URL.Path, "startSession"):
				body = `{"response":{"statusCode":200,"data":{"aimsid":"synthetic-session"}}}`
			case strings.HasSuffix(r.URL.Path, "getAuthToken"):
				body = `{"status":{"code":20000},"results":{"token":"synthetic-call","apiServer":"https://calls.okcdn.ru"}}`
			default:
				if err := r.ParseForm(); err != nil {
					return nil, err
				}
				switch r.Form.Get("method") {
				case "auth.anonymLogin":
					body = `{"session_key":"synthetic-call-session"}`
				case "vchat.joinConversationByLink":
					body = fmt.Sprintf(`{"turn_server":{"username":"synthetic-group-%d","credential":"synthetic","urls":["turn:relay.example:3478?transport=udp"]}}`, index)
				default:
					return nil, errors.New("unexpected fixture request")
				}
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
	}
	var wg sync.WaitGroup
	for stream := 1; stream <= 12; stream++ {
		wg.Go(func() {
			creds, err := g.GetCredentials(t.Context(), stream)
			if err != nil || creds.User != fmt.Sprintf("synthetic-group-%d", (stream-1)/5) {
				t.Errorf("stream %d received wrong guest group: %v", stream, err)
			}
		})
	}
	wg.Wait()
	for index := range starts {
		if got := starts[index].Load(); got != 1 {
			t.Fatalf("group %d created %d guest sessions, want one", index, got)
		}
	}
	g.DropCredentials(6)
	if _, err := g.GetCredentials(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	if starts[0].Load() != 1 || starts[1].Load() != 2 || starts[2].Load() != 1 {
		t.Fatal("invalidating one guest group changed another")
	}
}

func TestGuestGroupBoundariesSolverAndClose(t *testing.T) {
	g, err := NewGroups("https://calls.myteam.mail.ru/join/Synthetic", net.Dialer{}, false, 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := g.sessionFor(1)
	fifth, _ := g.sessionFor(5)
	sixth, _ := g.sessionFor(6)
	if first != fifth || first == sixth || len(g.sessions) != 2 {
		t.Fatal("guest boundaries differ from 5+5+2")
	}
	g.SetCaptchaSolver(func(context.Context, map[string]any) (string, error) { return "synthetic", nil })
	last, _ := g.sessionFor(12)
	for _, p := range []*Provider{first, sixth, last} {
		if p.solver == nil {
			t.Fatal("captcha solver not installed for an existing or lazy group")
		}
	}
	for _, id := range []int{0, -1, 13} {
		if _, err := g.GetCredentials(t.Context(), id); err == nil {
			t.Fatal("out-of-range stream accepted")
		}
	}
	g.Close()
	if _, err := g.GetCredentials(t.Context(), 1); !errors.Is(err, context.Canceled) {
		t.Fatal("closed group still accepted work")
	}
}
