package captchaview

type navigationResult uint8

const (
	navigationReady navigationResult = iota
	navigationIgnored
	navigationRetry
	navigationFailed
)

// WebView2 reports an interrupted redirect/replacement navigation as failure
// (OPERATION_CANCELED = 14). It must not terminate an interactive VK login.
// Real load errors also leave auth open, with Reload available; only the
// parent's accepted command, explicit close, or cancellation may end login.
func completedNavigation(auth, blocked, success bool, webError int32) navigationResult {
	if blocked {
		return navigationIgnored
	}
	if success {
		return navigationReady
	}
	if auth {
		if webError == 14 {
			return navigationIgnored
		}
		return navigationRetry
	}
	return navigationFailed
}
