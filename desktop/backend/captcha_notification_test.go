package backend

import "testing"

func TestCaptchaURLSurvivesConnectedPhaseUntilResolvedOrDisconnected(t *testing.T) {
	e := &Engine{}
	e.OnCaptcha("http://localhost:8765", false)
	e.OnState("connected", 1, 2, "")
	if e.captchaURL != "http://localhost:8765" {
		t.Fatal("working streams hid the pending verification")
	}
	e.OnCaptcha("", false)
	if e.captchaURL != "" {
		t.Fatal("completed verification was not cleared")
	}
	e.OnCaptcha("http://localhost:8765", false)
	e.OnState("idle", 0, 2, "")
	if e.captchaURL != "" || e.Status().CaptchaURL != "" {
		t.Fatal("disconnect retained an expired challenge")
	}
}

func TestCaptchaNotificationOpensOnlyCurrentChallenge(t *testing.T) {
	e := &Engine{captchaURL: "http://localhost:8765"}
	calls := 0
	open := func() { calls++ }
	e.openCurrentCaptcha("http://localhost:8765", open)
	if calls != 1 {
		t.Fatal("current captcha action ignored")
	}
	e.captchaURL = ""
	e.openCurrentCaptcha("http://localhost:8765", open)
	e.captchaURL = "http://localhost:8766"
	e.openCurrentCaptcha("http://localhost:8765", open)
	e.OnState("error", 0, 0, "disconnected")
	e.openCurrentCaptcha("http://localhost:8766", open)
	if calls != 1 {
		t.Fatal("stale notification opened an expired captcha")
	}
}

func TestCaptchaPresenterAutomaticallyOpensAndClosesWithoutDroppingWorkingStreams(t *testing.T) {
	e := &Engine{}
	var shown []string
	e.SetCaptchaPresenter(func(url string) { shown = append(shown, url) })
	e.OnCaptcha("http://localhost:8765", false)
	if len(shown) != 1 || shown[0] != "http://localhost:8765" {
		t.Fatal("captcha needs an extra UI click")
	}
	e.OnState("connected", 1, 2, "")
	if len(shown) != 1 {
		t.Fatal("working streams closed captcha")
	}
	e.OnCaptcha("", false)
	if len(shown) != 2 || shown[1] != "" {
		t.Fatal("completed verification window stayed open")
	}
	e.OnCaptcha("http://localhost:8765", false)
	e.OnState("idle", 0, 0, "")
	if shown[len(shown)-1] != "" {
		t.Fatal("disconnect kept verification window open")
	}
}

func TestAutomaticCaptchaIsDefaultAndExplicitManualChoiceIsPreserved(t *testing.T) {
	profile := DefaultServer()
	if profile.ManualCaptcha || profile.ToCoreConfig().VK.ManualCaptcha {
		t.Fatal("new profile skips automatic captcha solving")
	}
	profile.ManualCaptcha = true
	normalizeServer(&profile)
	if !profile.ManualCaptcha || !profile.ToCoreConfig().VK.ManualCaptcha {
		t.Fatal("explicit manual preference was silently reset")
	}
}
