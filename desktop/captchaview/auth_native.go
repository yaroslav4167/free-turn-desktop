//go:build (linux || darwin) && cgo

package captchaview

/*
#include <stdlib.h>
*/
import "C"

//export ft_vk_manual
func ft_vk_manual() { beginManualAuth() }

//export ft_vk_session
func ft_vk_session(cookies, ua *C.char) C.int {
	if emitVKSession(C.GoString(cookies), C.GoString(ua)) {
		return 1
	}
	return 0
}
