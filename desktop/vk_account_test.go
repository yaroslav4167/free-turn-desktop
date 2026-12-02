package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVKAvatarOnlyUsesTrustedHTTPSCDNs(t *testing.T) {
	for _, raw := range []string{"https://sun1.userapi.com/photo.jpg", "https://vkuserphoto.ru/avatar", "https://vk.com/photo"} {
		if !validVKAvatarURL(raw) {
			t.Fatal("valid CDN rejected", raw)
		}
	}
	for _, raw := range []string{"http://sun.userapi.com/a", "https://userapi.com.evil.test/a", "https://user@userapi.com/a", "https://127.0.0.1/a", "file:///etc/passwd", "data:image/svg+xml,test", "https://userapi.com:8765/a"} {
		if validVKAvatarURL(raw) {
			t.Fatal("unsafe avatar source accepted", raw)
		}
	}
}

func TestVKAccountWireSchemaHasOnlyPresentationMetadata(t *testing.T) {
	b, err := json.Marshal(VKAccount{Active: true, DisplayName: "Synthetic User", UserID: 42})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"cookies", "token", "password", "session", "userAgent"} {
		if strings.Contains(string(b), key) {
			t.Fatal("secret field in account response", key)
		}
	}
}
