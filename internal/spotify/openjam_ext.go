package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// OpenJamTrack carries track metadata including normalized HTTPS album art URL.
type OpenJamTrack struct {
	URI        string
	Title      string
	Artist     string
	ImageURL   string
	DurationMS int
	Explicit   bool
}

// OpenJamSnapshot is a single-shot Spotify Connect cluster snapshot with live-projected
// playback position, normalized album art, devices, and autoplay preview tracks.
type OpenJamSnapshot struct {
	ActiveDeviceID   string
	ActiveDeviceName string
	VolumePercent    int
	Track            *OpenJamTrack
	PositionMS       int
	IsPlaying        bool
	TimestampMS      int64
	Devices          []Device
	NextTracks       []OpenJamTrack
}

// NormalizeSpotifyImageURL converts spotify:image:<hash> URIs to https://i.scdn.co/image/<hash>.
func NormalizeSpotifyImageURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "spotify:image:") {
		return "https://i.scdn.co/image/" + strings.TrimPrefix(s, "spotify:image:")
	}
	return s
}

// OpenJamClusterSnapshot fetches playback, devices, and next_tracks in a single
// Spotify Connect request and projects live playback position accurately.
func (c *ConnectClient) OpenJamClusterSnapshot(ctx context.Context) (OpenJamSnapshot, error) {
	return withConnectState(ctx, c, func(state connectState) (OpenJamSnapshot, error) {
		return mapOpenJamSnapshot(state, time.Now().UnixMilli()), nil
	})
}

// OpenJamSearchTracks searches Spotify tracks via Pathfinder and extracts cover art URLs.
func (c *ConnectClient) OpenJamSearchTracks(ctx context.Context, query string, limit int) ([]OpenJamTrack, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("query required")
	}
	limit = normalizeSearchLimit(limit)
	payload, err := c.graphQL(ctx, "searchDesktop", searchVariables(query, limit, 0))
	if err != nil {
		// Fallback to standard Search without cover art if Pathfinder fails.
		res, serr := c.Search(ctx, "track", query, limit, 0)
		if serr != nil {
			return nil, err
		}
		out := make([]OpenJamTrack, 0, len(res.Items))
		for _, it := range res.Items {
			out = append(out, OpenJamTrack{
				URI:        it.URI,
				Title:      it.Name,
				Artist:     strings.Join(it.Artists, ", "),
				DurationMS: it.DurationMS,
				Explicit:   it.Explicit,
			})
		}
		return out, nil
	}

	seen := make(map[string]bool)
	out := make([]OpenJamTrack, 0, limit)
	walkMap(payload, func(entry map[string]any) {
		if len(out) >= limit {
			return
		}
		item, ok := extractItem(entry, "track")
		if !ok || item.URI == "" || seen[item.URI] {
			return
		}
		seen[item.URI] = true
		out = append(out, OpenJamTrack{
			URI:        item.URI,
			Title:      item.Name,
			Artist:     strings.Join(item.Artists, ", "),
			ImageURL:   extractBestImageURL(entry),
			DurationMS: item.DurationMS,
			Explicit:   item.Explicit,
		})
	})
	return out, nil
}

// ParseOpenJamClusterUpdate decodes a Spotify Dealer cluster_update JSON payload
// directly into an OpenJamSnapshot without making any HTTP round-trip.
func ParseOpenJamClusterUpdate(payload []byte, nowMs int64) (OpenJamSnapshot, bool) {
	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return OpenJamSnapshot{}, false
	}
	cluster := raw
	if c, ok := raw["cluster"].(map[string]any); ok {
		cluster = c
	}
	player, _ := cluster["player_state"].(map[string]any)
	devices, _ := cluster["devices"].(map[string]any)
	if player == nil && devices == nil {
		return OpenJamSnapshot{}, false
	}
	state := connectState{
		raw:            cluster,
		playerState:    player,
		devices:        devices,
		activeDeviceID: getString(cluster, "active_device_id"),
	}
	return mapOpenJamSnapshot(state, nowMs), true
}

func mapOpenJamSnapshot(state connectState, nowMs int64) OpenJamSnapshot {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	snap := OpenJamSnapshot{
		ActiveDeviceID: state.activeDeviceID,
		VolumePercent:  -1,
		TimestampMS:    nowMs,
		Devices:        mapDevices(state),
	}
	for _, d := range snap.Devices {
		if d.Active {
			snap.ActiveDeviceID = d.ID
			snap.ActiveDeviceName = d.Name
			snap.VolumePercent = d.Volume
			break
		}
	}

	player := state.playerState
	if player == nil {
		return snap
	}

	if paused, ok := player["is_paused"].(bool); ok {
		snap.IsPlaying = !paused
	} else {
		snap.IsPlaying = getBool(player, "is_playing")
	}

	if track, ok := extractOpenJamConnectTrack(player); ok {
		if track.DurationMS == 0 {
			track.DurationMS = getInt(player, "duration")
		}
		snap.Track = &track
	}

	// Project live playhead from position_as_of_timestamp + elapsed ms when playing.
	basePos := getInt(player, "position_as_of_timestamp")
	if basePos == 0 {
		basePos = getInt(player, "position_ms")
	}
	ts := int64(getInt(player, "timestamp"))
	refMs := int64(getInt(state.raw, "server_timestamp_ms"))
	if refMs <= 0 {
		refMs = nowMs
	}
	pos := basePos
	if snap.IsPlaying && ts > 0 && refMs > ts {
		elapsed := int(refMs - ts)
		if elapsed > 0 {
			pos += elapsed
		}
	}
	if snap.Track != nil && snap.Track.DurationMS > 0 && pos > snap.Track.DurationMS {
		pos = snap.Track.DurationMS
	}
	if pos < 0 {
		pos = 0
	}
	snap.PositionMS = pos

	if next, ok := player["next_tracks"].([]any); ok {
		for _, entry := range next {
			if len(snap.NextTracks) >= 10 {
				break
			}
			if tr, ok := extractOpenJamTrackEntry(entry); ok {
				if strings.HasPrefix(tr.URI, "spotify:track:") {
					snap.NextTracks = append(snap.NextTracks, tr)
				}
			}
		}
	}
	return snap
}

func extractOpenJamConnectTrack(player map[string]any) (OpenJamTrack, bool) {
	for _, key := range []string{"track", "item", "current_track"} {
		if raw, ok := player[key]; ok {
			if tr, ok := extractOpenJamTrackEntry(raw); ok {
				return tr, true
			}
		}
	}
	return OpenJamTrack{}, false
}

func extractOpenJamTrackEntry(value any) (OpenJamTrack, bool) {
	item, ok := extractConnectTrack(value)
	if !ok || item.URI == "" {
		return OpenJamTrack{}, false
	}
	img := ""
	if entry, ok := value.(map[string]any); ok {
		img = extractBestImageURL(entry)
	}
	return OpenJamTrack{
		URI:        item.URI,
		Title:      item.Name,
		Artist:     strings.Join(item.Artists, ", "),
		ImageURL:   img,
		DurationMS: item.DurationMS,
		Explicit:   item.Explicit,
	}, true
}

func extractBestImageURL(m map[string]any) string {
	// 1. Connect metadata image fields (prefer highest resolution).
	for _, path := range [][]string{
		{"metadata"},
		{"track", "metadata"},
	} {
		if meta, ok := getMap(m, path...); ok {
			for _, key := range []string{"image_xlarge_url", "image_large_url", "image_url", "image_small_url"} {
				if v := NormalizeSpotifyImageURL(getString(meta, key)); v != "" {
					return v
				}
			}
		}
	}
	// 2. Pathfinder coverArt.sources (pick widest image).
	bestURL := ""
	bestWidth := -1
	walkMap(m, func(node map[string]any) {
		if sources, ok := node["sources"].([]any); ok {
			for _, raw := range sources {
				src, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				u := NormalizeSpotifyImageURL(getString(src, "url"))
				if u == "" {
					continue
				}
				w := getInt(src, "width")
				if w > bestWidth || (bestURL == "" && u != "") {
					bestWidth = w
					bestURL = u
				}
			}
		}
	})
	return bestURL
}
