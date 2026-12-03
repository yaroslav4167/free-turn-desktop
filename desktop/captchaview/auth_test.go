package captchaview

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAuthNavigationRejectsLocalFilesAndApplicationSchemes(t *testing.T) {
	for _, raw := range []string{"https://id.vk.ru/account/", "https://vk.id/", "https://login.vk.com/", "https://vk-portal.net/"} {
		if !ValidAuthURL(raw) {
			t.Fatalf("SSO navigation rejected: %s", raw)
		}
	}
	for _, raw := range []string{"http://vk.ru/", "file:///etc/passwd", "javascript:alert(1)", "vk://login", "https://user@vk.ru/", "https://vk.ru:8765/"} {
		if ValidAuthURL(raw) {
			t.Fatalf("unsafe navigation accepted: %s", raw)
		}
	}
}

func TestAuthCookiesAreVKOnlyAndLoginHostWins(t *testing.T) {
	got := mergeAuthCookies([]authCookie{
		{"remixsid", "base", "vk.ru", "/"},
		{"remixsid", "preferred", "login.vk.ru", "/"},
		{"other", "kept", ".vk.ru", "/"},
		{"remixsid", "com", "vk.com", "/"},
		{"session", "SECRET-SSO", "unrelated.test", "/"},
		{"scope", "SECRET-PATH", "vk.ru", "/private"},
		{"remixsid", "SECRET-SUFFIX", "vk.ru.evil.test", "/"},
	})
	if !strings.Contains(got, "remixsid=preferred") || !strings.Contains(got, "other=kept") || strings.Contains(got, "SECRET") {
		t.Fatalf("cookie scoping or precedence broken: %s", got)
	}
}

func TestAuthCookiePrecedenceDoesNotDependOnNativeOrder(t *testing.T) {
	cookies := []authCookie{
		{"remixsid", "host", "login.vk.ru", "/"},
		{"remixsid", "domain", ".login.vk.ru", "/"},
		{"remixsid", "parent", ".vk.ru", "/"},
	}
	for range 2 {
		if got := mergeAuthCookies(cookies); got != "remixsid=host" {
			t.Fatalf("host cookie lost: %s", got)
		}
		cookies[0], cookies[2] = cookies[2], cookies[0]
	}
}

func TestLoginVerifiesBeforeAcceptingAndAllowsRetry(t *testing.T) {
	commands := make(chan string, 8)
	calls := 0
	verify := func(_ context.Context, s VKSession) (VKSession, error) {
		calls++
		if calls == 1 {
			return VKSession{}, errors.New("synthetic verification failure")
		}
		return VKSession{Cookies: "remixsid=synthetic-rotated", UserAgent: "synthetic-UA"}, nil
	}
	run := func(_ context.Context, cfg childConfig, input <-chan string, emit func(string)) error {
		if !cfg.Auth || cfg.URL != VKLoginURL {
			t.Fatal("login process is not isolated to the fixed start page")
		}
		raw, _ := json.Marshal(VKSession{Cookies: "remixsid=synthetic", UserAgent: "synthetic-UA"})
		emit("SESSION " + string(raw))
		if command := <-input; command != "rejected" {
			t.Fatal("unverified cookies accepted", command)
		}
		emit("SESSION " + string(raw))
		if command := <-input; command != "accepted" {
			t.Fatal("verified login did not close", command)
		}
		return nil
	}
	got, err := loginWithRunner(t.Context(), Labels{}, commands, verify, run)
	if err != nil || calls != 2 || got.Cookies != "remixsid=synthetic-rotated" {
		t.Fatal("verification result was not used", got, err)
	}
}

func TestCancelledLoginDoesNotReturnSession(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	run := func(_ context.Context, _ childConfig, _ <-chan string, emit func(string)) error {
		emit(`SESSION {"cookies":"remixsid=synthetic"}`)
		cancel()
		return nil
	}
	verify := func(_ context.Context, s VKSession) (VKSession, error) { return s, nil }
	got, err := loginWithRunner(ctx, Labels{}, make(chan string, 8), verify, run)
	if !errors.Is(err, context.Canceled) || got.Cookies != "" {
		t.Fatal("cancelled login leaked a successful session", got, err)
	}
}

func TestClosingLoginIsCancellationNotWindowFailure(t *testing.T) {
	for _, failed := range []bool{false, true} {
		run := func(context.Context, childConfig, <-chan string, func(string)) error {
			if failed {
				return errors.New("synthetic process failure")
			}
			return nil
		}
		verify := func(_ context.Context, s VKSession) (VKSession, error) {
			t.Fatal("closing the window must not verify or replace the account")
			return s, nil
		}
		got, err := loginWithRunner(t.Context(), Labels{}, make(chan string, 8), verify, run)
		if got.Cookies != "" || err == nil || errors.Is(err, context.Canceled) == failed {
			t.Fatal("window close and process failure were not distinguished", err)
		}
	}
}

func TestSecretProtocolRequiresAuthMode(t *testing.T) {
	for _, auth := range []bool{false, true} {
		var events []string
		w := &protocolWriter{auth: auth, emit: func(s string) { events = append(events, s) }}
		_, _ = w.Write([]byte(`SESSION {"cookies":"remixsid=synthetic"}` + "\n"))
		if (len(events) == 1) != auth {
			t.Fatal("secret protocol accepted outside isolated auth mode", auth, events)
		}
	}
	for _, cookies := range []string{"", "guest=1", "remixsid=DELETED", "remixsid=synthetic\ninjected=1"} {
		if validSession(VKSession{Cookies: cookies}) {
			t.Fatal("invalid session accepted")
		}
	}
}
