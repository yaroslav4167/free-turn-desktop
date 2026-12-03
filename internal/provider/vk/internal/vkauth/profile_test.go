package vkauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk/internal/browserprofile"
)

func TestProfileVerificationChecksWebTokenRotatesCookiesAndLoadsIdentity(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "remixsid=synthetic" {
			t.Error("account cookies missing from token verification")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("app_id") != vkWebTokenAppID {
			t.Error("wrong verification app")
		}
		http.SetCookie(w, &http.Cookie{Name: "remixsid", Value: "synthetic-rotated", Path: "/"})
		fmt.Fprint(w, `{"type":"okay","data":{"access_token":"SYNTHETIC-TOKEN","user_id":"42"}}`)
	})
	mux.HandleFunc("/users", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("account cookies leaked to profile API")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("access_token") != "SYNTHETIC-TOKEN" {
			t.Error("verified token missing")
		}
		if r.Form.Get("user_ids") != "42" {
			t.Error("verified account ID missing from profile lookup")
		}
		fmt.Fprint(w, `{"response":[{"id":42,"first_name":"Synthetic","last_name":"User","screen_name":"synthetic","has_photo":1,"photo_200":"https://sun.userapi.com/synthetic.jpg"}]}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := &stdHTTPDoer{client: server.Client()}
	session, profile, err := verifyProfile(t.Context(), client, browserprofile.For(browserprofile.Desktop, "test"),
		endpoints{webToken: server.URL + "/token", checkCookieHost: func(string) bool { return true }}, server.URL+"/users",
		SessionData{Cookies: "remixsid=synthetic", UserAgent: "synthetic-UA"})
	if err != nil {
		t.Fatal(err)
	}
	if session.Cookies != "remixsid=synthetic-rotated" || profile.DisplayName != "Synthetic User" || profile.UserID != 42 || profile.ScreenName != "synthetic" {
		t.Fatal("incorrect verified identity", profile)
	}
	b, _ := json.Marshal(profile)
	for _, secret := range []string{"SYNTHETIC-TOKEN", "synthetic-rotated", "https://sun.userapi.com"} {
		if strings.Contains(string(b), secret) {
			t.Fatal("secret or remote avatar URL exposed in presentation JSON")
		}
	}
}

func TestProfileResponseCannotChangeVerifiedAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users" {
			fmt.Fprint(w, `{"response":[{"id":99,"first_name":"Another account","photo_200":"https://sun.userapi.com/other.jpg"}]}`)
			return
		}
		fmt.Fprint(w, `{"type":"okay","data":{"access_token":"synthetic","user_id":42}}`)
	}))
	defer srv.Close()
	_, p, err := verifyProfile(t.Context(), &stdHTTPDoer{client: srv.Client()}, browserprofile.For(browserprofile.Desktop, "test"),
		endpoints{webToken: srv.URL + "/token"}, srv.URL+"/users", SessionData{Cookies: "remixsid=synthetic"})
	if err != nil || p.UserID != 42 || p.DisplayName != "id42" || p.PhotoURL != "" {
		t.Fatal("profile response changed the verified identity")
	}
}

func TestProfileRefreshRecoversMetadataAndPersistsRotatedCookies(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users" {
			if requests.Add(1) == 1 {
				fmt.Fprint(w, `{"error":{"error_code":5,"error_msg":"another ip address"}}`)
			} else {
				fmt.Fprint(w, `{"response":[{"id":42,"first_name":"Synthetic","last_name":"User"}]}`)
			}
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "remixsid", Value: "rotated", Path: "/"})
		fmt.Fprint(w, `{"type":"okay","data":{"access_token":"synthetic","user_id":42}}`)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), SessionFile)
	a := newTestAccount(t, srv, AccountConfig{Initial: SessionData{Cookies: "remixsid=initial"}, StatePaths: []string{path}})
	defer a.Close()
	for _, name := range []string{"id42", "Synthetic User"} {
		p, err := a.RefreshProfile(t.Context())
		if err != nil || p.DisplayName != name || !a.HasSession() {
			t.Fatal("profile refresh rejected a usable session", err)
		}
	}
	s, err := LoadSessionFile(path)
	if err != nil || s.Cookies != "remixsid=rotated" {
		t.Fatal("refreshed cookies not persisted")
	}
}

func TestProfileRefreshCannotRestoreReplacedSession(t *testing.T) {
	for _, action := range []string{"logout", "new login"} {
		t.Run(action, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/users" {
					close(started)
					<-release
					fmt.Fprint(w, `{"response":[{"id":42,"first_name":"Old account"}]}`)
					return
				}
				fmt.Fprint(w, `{"type":"okay","data":{"access_token":"synthetic","user_id":42}}`)
			}))
			defer srv.Close()
			a := newTestAccount(t, srv, AccountConfig{Initial: SessionData{Cookies: "remixsid=old"}})
			defer a.Close()
			done := make(chan error, 1)
			go func() { _, err := a.RefreshProfile(t.Context()); done <- err }()
			<-started
			want := ""
			if action == "logout" {
				if err := a.ClearSession(); err != nil {
					t.Fatal(err)
				}
			} else {
				want = "remixsid=new"
				if err := a.SetSession(want, ""); err != nil {
					t.Fatal(err)
				}
			}
			close(release)
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal("stale profile refresh accepted", err)
			}
			if a.Cookies() != want {
				t.Fatal("stale refresh restored old session")
			}
		})
	}
}

func TestGuestCookiesCannotBecomeAnAuthorizedProfile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"type":"error","data":{}}`)
	}))
	defer server.Close()
	s, p, err := verifyProfile(t.Context(), &stdHTTPDoer{client: server.Client()}, browserprofile.For(browserprofile.Desktop, "test"),
		endpoints{webToken: server.URL}, server.URL, SessionData{Cookies: "guest=synthetic"})
	if !errors.Is(err, ErrSessionExpired) || s.Cookies != "" || p.DisplayName != "" {
		t.Fatal("guest session accepted", err)
	}
}

func TestVerifiedSessionSurvivesTemporaryProfileAPIErrorWithoutStaleAvatar(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"type":"okay","data":{"access_token":"SYNTHETIC-TOKEN","user_id":42}}`)
	}))
	defer server.Close()
	s, p, err := verifyProfile(t.Context(), &stdHTTPDoer{client: server.Client()}, browserprofile.For(browserprofile.Desktop, "test"),
		endpoints{webToken: server.URL}, server.URL+"/users", SessionData{Cookies: "remixsid=synthetic"})
	if err != nil || s.Cookies == "" || p.UserID != 42 || p.DisplayName != "id42" || p.PhotoURL != "" {
		t.Fatal("profile fallback corrupted verified sign-in", p, err)
	}
}
