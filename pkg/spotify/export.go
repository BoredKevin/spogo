// Package spotify re-exports spogo's internal Spotify Connect client and cookie
// token provider for external Go consumers without modifying upstream files.
package spotify

import (
	"context"
	"net/http"

	icookies "github.com/steipete/spogo/internal/cookies"
	ispotify "github.com/steipete/spogo/internal/spotify"
)

type (
	ConnectClient       = ispotify.ConnectClient
	ConnectOptions      = ispotify.ConnectOptions
	CookieTokenProvider = ispotify.CookieTokenProvider
	Token               = ispotify.Token
	Item                = ispotify.Item
	Device              = ispotify.Device
	PlaybackStatus      = ispotify.PlaybackStatus
	PlaybackSample      = ispotify.PlaybackSample
	Queue               = ispotify.Queue
	SearchResult        = ispotify.SearchResult

	OpenJamTrack    = ispotify.OpenJamTrack
	OpenJamSnapshot = ispotify.OpenJamSnapshot

	CookieSource     = icookies.Source
	FileCookieSource = icookies.FileSource
)

// NewConnectClient constructs a spogo Spotify Connect client.
func NewConnectClient(opts ConnectOptions) (*ConnectClient, error) {
	return ispotify.NewConnectClient(opts)
}

// ParseOpenJamClusterUpdate parses a Spotify Dealer cluster_update payload directly.
func ParseOpenJamClusterUpdate(payload []byte, nowMs int64) (OpenJamSnapshot, bool) {
	return ispotify.ParseOpenJamClusterUpdate(payload, nowMs)
}

// NormalizeSpotifyImageURL converts spotify:image:<id> URIs to HTTPS i.scdn.co URLs.
func NormalizeSpotifyImageURL(raw string) string {
	return ispotify.NormalizeSpotifyImageURL(raw)
}

// StaticCookieSource supplies in-memory sp_dc / sp_t cookies to spogo.
type StaticCookieSource struct {
	SpDC string
	SpT  string
}

// Cookies implements CookieSource.
func (s StaticCookieSource) Cookies(_ context.Context) ([]*http.Cookie, error) {
	out := make([]*http.Cookie, 0, 2)
	if s.SpDC != "" {
		out = append(out, &http.Cookie{Name: "sp_dc", Value: s.SpDC, Domain: ".spotify.com", Path: "/"})
	}
	if s.SpT != "" {
		out = append(out, &http.Cookie{Name: "sp_t", Value: s.SpT, Domain: ".spotify.com", Path: "/"})
	}
	return out, nil
}
