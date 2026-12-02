package vkauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk/internal/browserprofile"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk/internal/personanet"
)

type UserProfile struct {
	UserID      int64  `json:"userId"`
	DisplayName string `json:"displayName"`
	ScreenName  string `json:"screenName"`
	PhotoURL    string `json:"-"`
}

// VerifySession follows the Android client: web_token verifies account cookies,
// then users.get supplies presentation metadata. No tokens leave this package.
func VerifySession(ctx context.Context, dialer net.Dialer, raw, ua string) (SessionData, UserProfile, error) {
	s, err := ParseSessionInput(raw)
	if err != nil {
		return SessionData{}, UserProfile{}, err
	}
	if ua = sanitizeUA(ua); ua != "" {
		s.UserAgent = ua
	}
	p := browserprofile.For(browserprofile.Desktop, "desktop-vk-auth")
	client, err := personanet.NewClient(p, dialer)
	if err != nil {
		return SessionData{}, UserProfile{}, err
	}
	defer client.CloseIdleConnections()
	return verifyProfile(ctx, client, p, defaultEndpoints(), "https://api.vk.ru/method/users.get?v=5.282&client_id=6287487", s)
}

func verifyProfile(ctx context.Context, client httpDoer, p browserprofile.Profile, ep endpoints, usersURL string, s SessionData) (SessionData, UserProfile, error) {
	var token struct {
		Type string `json:"type"`
		Data struct {
			AccessToken string      `json:"access_token"`
			UserID      json.Number `json:"user_id"`
		} `json:"data"`
	}
	rotated, err := postForm(ctx, client, p, s.UserAgent, ep.webToken,
		url.Values{"version": {"1"}, "app_id": {vkWebTokenAppID}}, s.Cookies, ep.checkCookieHost, &token)
	if err != nil {
		return SessionData{}, UserProfile{}, err
	}
	if token.Type != "okay" || token.Data.AccessToken == "" {
		return SessionData{}, UserProfile{}, ErrSessionExpired
	}
	store := newCookieStore(s.Cookies)
	store.merge(rotated, time.Now())
	s.Cookies = store.header()
	id, _ := token.Data.UserID.Int64()
	out := UserProfile{UserID: id}
	if id > 0 {
		out.DisplayName = fmt.Sprintf("id%d", id)
	}
	var users struct {
		Response []struct {
			ID         int64  `json:"id"`
			FirstName  string `json:"first_name"`
			LastName   string `json:"last_name"`
			ScreenName string `json:"screen_name"`
			Photo200   string `json:"photo_200"`
			Photo100   string `json:"photo_100"`
			HasPhoto   *int   `json:"has_photo"`
		} `json:"response"`
	}
	_, err = postForm(ctx, client, p, s.UserAgent, usersURL, url.Values{
		"access_token": {token.Data.AccessToken}, "fields": {"screen_name,photo_200,photo_100,has_photo"},
	}, "", nil, &users)
	// A missing avatar or temporary users.get failure must not reject a verified
	// web session. Never attach somebody else's cached profile as a fallback.
	if err == nil && len(users.Response) > 0 {
		u := users.Response[0]
		out.UserID, out.ScreenName = u.ID, strings.TrimSpace(u.ScreenName)
		out.DisplayName = strings.TrimSpace(u.FirstName + " " + u.LastName)
		if out.DisplayName == "" && u.ID > 0 {
			out.DisplayName = fmt.Sprintf("id%d", u.ID)
		}
		if u.HasPhoto == nil || *u.HasPhoto != 0 {
			out.PhotoURL = u.Photo200
			if out.PhotoURL == "" {
				out.PhotoURL = u.Photo100
			}
			lower := strings.ToLower(out.PhotoURL)
			if strings.Contains(lower, "/images/camera_") || strings.Contains(lower, "/images/deactivated_") {
				out.PhotoURL = ""
			}
		}
	}
	if ctx.Err() != nil {
		return SessionData{}, UserProfile{}, ctx.Err()
	}
	return s, out, nil
}
