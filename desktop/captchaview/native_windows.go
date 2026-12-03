//go:build windows

package captchaview

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var ole32 = windows.NewLazySystemDLL("ole32.dll")
var captchaHWND atomic.Uintptr

type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSmall                          uintptr
}
type windowMessage struct {
	Window         uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          struct{ X, Y int32 }
	Private        uint32
}

func winCall(name string, args ...uintptr) uintptr {
	result, _, _ := user32.NewProc(name).Call(args...)
	return result
}
func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func nativeCommand(command int) {
	if hwnd := captchaHWND.Load(); hwnd != 0 {
		message := uintptr(0x8001)
		if command == 2 || command == 4 {
			message = 0x0010
		}
		if command == 3 {
			message = 0x8002
		}
		if command == 5 {
			message = 0x8003
		}
		winCall("PostMessageW", hwnd, message, 0, 0)
	}
}

// Small bridge-free COM event handlers for the base WebView2 navigation API.
// The indices below are the stable ICoreWebView2 / event-args ABI, not Wails IPC.
type viewEvent struct {
	vtbl   *[4]uintptr
	invoke func(*comObject)
}

type comObject struct{ vtbl *[64]uintptr }

var eventVTable = [4]uintptr{
	syscall.NewCallback(func(this *viewEvent, iid unsafe.Pointer, out *unsafe.Pointer) uintptr {
		if out == nil {
			return 0x80004003
		}
		*out = unsafe.Pointer(this)
		return 0
	}),
	syscall.NewCallback(func(*viewEvent) uintptr { return 1 }),
	syscall.NewCallback(func(*viewEvent) uintptr { return 1 }),
	syscall.NewCallback(func(this *viewEvent, sender *comObject, args *comObject) uintptr { this.invoke(args); return 0 }),
}

// GetCookies is asynchronous. Do not use the synchronous convenience wrapper
// in go-webview2 v1.0.22: its third argument is not a cookie-list out pointer.
type cookiesEvent struct {
	vtbl   *[4]uintptr
	refs   atomic.Int32
	invoke func(uintptr, *edge.ICoreWebView2CookieList)
}

var cookiesVTable = [4]uintptr{
	syscall.NewCallback(func(this *cookiesEvent, iid *windows.GUID, out *unsafe.Pointer) uintptr {
		if out == nil {
			return 0x80004003
		}
		*out = nil
		unknown := windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
		cookies := windows.GUID{Data1: 0x5a4f5069, Data2: 0x5c15, Data3: 0x47c3, Data4: [8]byte{0x86, 0x46, 0xf4, 0xde, 0x1c, 0x11, 0x66, 0x70}}
		if iid == nil || (*iid != unknown && *iid != cookies) {
			return 0x80004002
		}
		*out = unsafe.Pointer(this)
		this.refs.Add(1)
		return 0
	}),
	syscall.NewCallback(func(this *cookiesEvent) uintptr { return uintptr(this.refs.Add(1)) }),
	syscall.NewCallback(func(this *cookiesEvent) uintptr { return uintptr(this.refs.Add(-1)) }),
	syscall.NewCallback(func(this *cookiesEvent, hr uintptr, list *edge.ICoreWebView2CookieList) uintptr {
		this.invoke(hr, list)
		return 0
	}),
}

func comString(object *comObject, slot int) (string, error) {
	var value *uint16
	if comCall(object, slot, uintptr(unsafe.Pointer(&value))) != 0 || value == nil {
		return "", errors.New("native string unavailable")
	}
	defer ole32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(value)))
	return windows.UTF16PtrToString(value), nil
}

func comCall(object *comObject, slot int, args ...uintptr) uintptr {
	result, _, _ := syscall.SyscallN(object.vtbl[slot], append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)...)
	return result
}
func eventURI(args *comObject) string {
	var value *uint16
	if comCall(args, 3, uintptr(unsafe.Pointer(&value))) != 0 || value == nil {
		return ""
	}
	defer ole32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(value)))
	return windows.UTF16PtrToString(value)
}

func showNavigationError(hwnd uintptr, labels Labels) {
	warning := labels.LoadError
	if warning == "" {
		warning = "Could not load the page. Select Reload to retry."
	}
	winCall("SetWindowTextW", hwnd, uintptr(unsafe.Pointer(wide(labels.Title+" · "+warning))))
}

func runNative(cfg childConfig) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole32.NewProc("CoInitializeEx").Call(0, 2)
	if hr != 0 && hr != 1 {
		return errors.New("WebView2 COM initialization unavailable")
	}
	defer ole32.NewProc("CoUninitialize").Call()
	var browser *edge.Chromium
	var collectSession func()
	var navigate func(string)
	var reloadButton, externalButton uintptr
	closing := false
	proc := syscall.NewCallback(func(hwnd uintptr, message uint32, wparam, lparam uintptr) uintptr {
		switch message {
		case 0x0113: // WM_TIMER: login can complete inside a SPA without navigation.
			if cfg.Auth && !closing && collectSession != nil {
				collectSession()
			}
			return 0
		case 0x0005: // WM_SIZE
			if wparam == 1 {
				return 0
			} // A minimised window has no drawable webview bounds.
			width := int32(uint16(lparam))
			height := int32(uint16(lparam >> 16))
			winCall("MoveWindow", externalButton, uintptr(max(168, width-268)), 8, 260, 28, 1)
			if width > 0 && height > 44 && browser != nil && browser.GetController() != nil {
				browser.Resize()
			}
			return 0
		case 0x0111: // WM_COMMAND
			if wparam&0xffff == 1 && !closing && navigate != nil {
				navigate(cfg.URL)
			}
			if wparam&0xffff == 2 {
				if cfg.Auth {
					beginManualAuth()
					if collectSession != nil {
						collectSession()
					}
					return 0
				}
				fmt.Println("EXTERNAL")
				winCall("PostMessageW", hwnd, 0x0010, 0, 0)
			}
			return 0
		case 0x8001:
			winCall("ShowWindow", hwnd, 9)
			winCall("SetForegroundWindow", hwnd)
			return 0
		case 0x8003:
			if cfg.Auth && !closing {
				winCall("MessageBoxW", hwnd, uintptr(unsafe.Pointer(wide(cfg.Labels.Error))), uintptr(unsafe.Pointer(wide(cfg.Labels.Title))), 0x30)
			}
			return 0
		case 0x8002:
			if !closing {
				fmt.Println("FAILED")
			}
			winCall("PostMessageW", hwnd, 0x0010, 0, 0)
			return 0
		case 0x0010:
			if !closing {
				fmt.Println("CLOSED")
			}
			closing = true
			winCall("KillTimer", hwnd, 1)
			if browser != nil {
				browser.ShuttingDown()
			}
			winCall("DestroyWindow", hwnd)
			return 0
		case 0x0002:
			captchaHWND.Store(0)
			winCall("PostQuitMessage", 0)
			return 0
		}
		return winCall("DefWindowProcW", hwnd, uintptr(message), wparam, lparam)
	})
	instance, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	brush, _, _ := windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush").Call(0x241c1b)
	defer windows.NewLazySystemDLL("gdi32.dll").NewProc("DeleteObject").Call(brush)
	className := wide("FreeTurnCaptchaWindow")
	class := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Proc: proc, Instance: instance, ClassName: className, Background: brush}
	if winCall("RegisterClassExW", uintptr(unsafe.Pointer(&class))) == 0 {
		return errors.New("captcha window registration failed")
	}
	hwnd := winCall("CreateWindowExW", 0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(wide(cfg.Labels.Title))), 0x10cf0000, 0x80000000, 0x80000000, 740, 740, 0, 0, instance, 0)
	if hwnd == 0 {
		return errors.New("captcha window creation failed")
	}
	captchaHWND.Store(hwnd)
	defer func() {
		if captchaHWND.Swap(0) != 0 {
			winCall("DestroyWindow", hwnd)
		}
	}()
	reloadButton = winCall("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("BUTTON"))), uintptr(unsafe.Pointer(wide(cfg.Labels.Reload))), 0x50010000, 8, 8, 150, 28, hwnd, 1, instance, 0)
	externalButton = winCall("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("BUTTON"))), uintptr(unsafe.Pointer(wide(cfg.Labels.External))), 0x50010000, 450, 8, 260, 28, hwnd, 2, instance, 0)
	font, _, _ := windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject").Call(17)
	winCall("SendMessageW", reloadButton, 0x0030, font, 1)
	winCall("SendMessageW", externalButton, 0x0030, font, 1)
	var dark int32 = 1
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	browser = edge.NewChromium()
	browser.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	browser.DataPath = cfg.CacheDir
	browser.SetErrorCallback(func(error) { nativeCommand(3) })
	if !browser.Embed(hwnd) || browser.GetController() == nil || closing {
		return errors.New("WebView2 unavailable")
	}
	settings, err := browser.GetSettings()
	if err != nil {
		return err
	}
	defer settings.Release()
	nativeUA := ""
	if cfg.Auth {
		// Query the extended interface explicitly; the v1 settings vtable does
		// not promise a UserAgent slot. Read the COM out pointer directly.
		settings2 := settings.GetICoreWebView2Settings2()
		if settings2 == nil {
			return errors.New("VK user-agent access unavailable")
		}
		pointer := (*comObject)(unsafe.Pointer(settings2))
		nativeUA, err = comString(pointer, 21)
		comCall(pointer, 2)
		if err != nil {
			return err
		}
	}
	for _, configure := range []func(bool) error{settings.PutIsWebMessageEnabled, settings.PutAreHostObjectsAllowed, settings.PutAreDevToolsEnabled, settings.PutAreDefaultContextMenusEnabled, settings.PutAreDefaultScriptDialogsEnabled} {
		if err = configure(false); err != nil {
			return err
		}
	}
	browser.SetBackgroundColour(14, 15, 20, 255)
	browser.SetPadding(edge.Rect{Top: 44})
	webview, err := browser.GetController().GetCoreWebView2()
	if err != nil {
		return err
	}
	navigate = func(uri string) {
		// Chromium.Navigate invokes os.Exit even after SetErrorCallback.
		// Use the HRESULT-returning API so a failed VK/SSO navigation is
		// recoverable instead of terminating the entire login child.
		if err := webview.Navigate(uri); err != nil {
			if cfg.Auth {
				showNavigationError(hwnd, cfg.Labels)
			} else {
				nativeCommand(3)
			}
		}
	}
	blockedNavigation := false
	validNavigation := ValidURL
	if cfg.Auth {
		validNavigation = ValidAuthURL
	}
	navigation := &viewEvent{vtbl: &eventVTable, invoke: func(args *comObject) {
		if uri := eventURI(args); !validNavigation(uri) && uri != "about:blank" {
			blockedNavigation = true
			comCall(args, 8, 1)
		}
	}}
	popup := &viewEvent{vtbl: &eventVTable, invoke: func(args *comObject) {
		comCall(args, 6, 1)
		if uri := eventURI(args); cfg.Auth && ValidAuthURL(uri) {
			navigate(uri)
		}
	}}
	var pinned runtime.Pinner
	if cfg.Auth {
		manager, err := browser.GetCookieManager()
		if err != nil {
			return errors.New("VK cookie access unavailable")
		}
		defer manager.Release()
		reading := false
		handler := &cookiesEvent{vtbl: &cookiesVTable, invoke: func(hr uintptr, list *edge.ICoreWebView2CookieList) {
			reading = false
			if closing || hr != 0 || list == nil {
				return
			}
			count, err := list.GetCount()
			if err != nil || count > 2048 {
				return
			}
			var cookies []authCookie
			for i := uint32(0); i < count; i++ {
				c, err := list.GetItem(i)
				if err != nil {
					return
				}
				pointer := (*comObject)(unsafe.Pointer(c))
				name, nerr := comString(pointer, 3)
				value, verr := comString(pointer, 4)
				domain, derr := comString(pointer, 6)
				path, perr := comString(pointer, 7)
				expires, eerr := c.GetExpires()
				c.Release()
				if nerr != nil || verr != nil || derr != nil || perr != nil || eerr != nil {
					return
				}
				if expires > 0 && expires <= float64(time.Now().Unix()) {
					continue
				}
				cookies = append(cookies, authCookie{name, value, domain, path})
			}
			if emitVKSession(mergeAuthCookies(cookies), nativeUA) {
				winCall("PostMessageW", hwnd, 0x0010, 0, 0)
			}
		}}
		handler.refs.Store(1)
		pinned.Pin(handler)
		collectSession = func() {
			if reading || closing {
				return
			}
			reading = true
			if comCall((*comObject)(unsafe.Pointer(manager)), 5, uintptr(unsafe.Pointer(wide(""))), uintptr(unsafe.Pointer(handler))) != 0 {
				reading = false
			}
		}
	}
	pinned.Pin(navigation)
	pinned.Pin(popup)
	defer pinned.Unpin()
	var tokens [3]int64
	for i, registration := range []struct {
		slot    int
		handler *viewEvent
	}{{7, navigation}, {17, navigation}, {44, popup}} {
		if comCall((*comObject)(unsafe.Pointer(webview)), registration.slot, uintptr(unsafe.Pointer(registration.handler)), uintptr(unsafe.Pointer(&tokens[i]))) != 0 {
			return errors.New("WebView2 navigation isolation unavailable")
		}
	}
	browser.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
		var success int32
		if closing {
			return
		}
		readOK := comCall((*comObject)(unsafe.Pointer(args)), 3, uintptr(unsafe.Pointer(&success))) == 0
		var webError int32 = -1
		if readOK && success == 0 {
			comCall((*comObject)(unsafe.Pointer(args)), 4, uintptr(unsafe.Pointer(&webError)))
		}
		outcome := completedNavigation(cfg.Auth, blockedNavigation, readOK && success != 0, webError)
		blockedNavigation = false
		switch outcome {
		case navigationIgnored:
			return
		case navigationRetry:
			// A non-modal, credential-free warning. Do not send FAILED or
			// WM_CLOSE on redirects, offline pages, TLS errors or failed SSO.
			showNavigationError(hwnd, cfg.Labels)
			return
		case navigationFailed:
			nativeCommand(3)
			return
		}
		winCall("SetWindowTextW", hwnd, uintptr(unsafe.Pointer(wide(cfg.Labels.Title))))
		if cfg.Auth && !closing && collectSession != nil {
			collectSession()
		}
	}
	fmt.Println("READY")
	navigate(cfg.URL)
	if cfg.Auth {
		winCall("SetTimer", hwnd, 1, 2000, 0)
	}
	browser.Resize()
	var message windowMessage
	for int32(winCall("GetMessageW", uintptr(unsafe.Pointer(&message)), 0, 0, 0)) > 0 {
		winCall("TranslateMessage", uintptr(unsafe.Pointer(&message)))
		winCall("DispatchMessageW", uintptr(unsafe.Pointer(&message)))
	}
	// Close on the owning UI thread. No host objects/message callbacks were bound.
	comCall((*comObject)(unsafe.Pointer(browser.GetController())), 24)
	runtime.KeepAlive(navigation)
	runtime.KeepAlive(popup)
	runtime.KeepAlive(browser)
	return nil
}
