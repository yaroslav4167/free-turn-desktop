package captchaview

import "testing"

func TestVKRedirectsAndLoadErrorsNeverCloseLogin(t *testing.T) {
	for _, status := range []int32{-1, 0, 1, 7, 9, 11, 14, 15, 17} {
		got := completedNavigation(true, false, false, status)
		if got == navigationFailed || got == navigationReady {
			t.Fatalf("auth navigation status %d could close or accept login", status)
		}
		if status == 14 && got != navigationIgnored {
			t.Fatal("redirect cancellation displayed as a load error")
		}
	}
	if completedNavigation(true, false, true, 0) != navigationReady {
		t.Fatal("successful page did not allow cookie checks")
	}
	if completedNavigation(true, true, false, 14) != navigationIgnored {
		t.Fatal("blocked navigation was not ignored")
	}
	if completedNavigation(false, false, false, 7) != navigationFailed {
		t.Fatal("legacy captcha fallback behavior changed")
	}
}
