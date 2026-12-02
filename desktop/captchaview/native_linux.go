//go:build linux && cgo

package captchaview

/*
#cgo webkit2_41 pkg-config: gtk+-3.0 webkit2gtk-4.1
#cgo !webkit2_41 pkg-config: gtk+-3.0 webkit2gtk-4.0
#include <stdlib.h>
int ft_captcha_run(const char*, const char*, const char*, const char*, int, const char*);
void ft_captcha_command(int);
*/
import "C"

import (
	"errors"
	"runtime"
	"unsafe"
)

func runNative(cfg childConfig) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	url, title, reload, external := C.CString(cfg.URL), C.CString(cfg.Labels.Title), C.CString(cfg.Labels.Reload), C.CString(cfg.Labels.External)
	defer C.free(unsafe.Pointer(url))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(reload))
	defer C.free(unsafe.Pointer(external))
	auth := C.int(0)
	if cfg.Auth {
		auth = 1
	}
	notice := C.CString(cfg.Labels.Error)
	defer C.free(unsafe.Pointer(notice))
	if C.ft_captcha_run(url, title, reload, external, auth, notice) != 0 {
		return errors.New("native captcha window failed")
	}
	return nil
}

func nativeCommand(command int) { C.ft_captcha_command(C.int(command)) }
