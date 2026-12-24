package spotify

import "testing"

func TestNormalizeSpotifyImageURL(t *testing.T) {
	if got := NormalizeSpotifyImageURL("spotify:image:ab67616d0000b2731234"); got != "https://i.scdn.co/image/ab67616d0000b2731234" {
		t.Fatalf("unexpected normalized image URL: %q", got)
	}
	if got := NormalizeSpotifyImageURL("https://i.scdn.co/image/xyz"); got != "https://i.scdn.co/image/xyz" {
		t.Fatalf("expected https URL unchanged, got %q", got)
	}
}

func TestParseOpenJamClusterUpdateProjectsLivePositionAndArt(t *testing.T) {
	payload := []byte(`{
		"cluster": {
			"active_device_id": "dev-1",
			"server_timestamp_ms": 1700000045000,
			"devices": {
				"dev-1": {"name": "Desktop", "device_type": "Computer", "volume": 65535}
			},
			"player_state": {
				"timestamp": 1700000000000,
				"position_as_of_timestamp": 10000,
				"is_paused": false,
				"duration": 200000,
				"track": {
					"uri": "spotify:track:abc",
					"metadata": {
						"title": "Midnight City",
						"artist_name": "M83",
						"duration": "200000",
						"image_xlarge_url": "spotify:image:ab67616d0000b273999"
					}
				}
			}
		}
	}`)

	snap, ok := ParseOpenJamClusterUpdate(payload, 1700000045000)
	if !ok {
		t.Fatal("expected cluster update to parse")
	}
	// 10000ms + (45000ms elapsed) = 55000ms
	if snap.PositionMS != 55000 {
		t.Fatalf("expected live projected position 55000, got %d", snap.PositionMS)
	}
	if snap.Track == nil || snap.Track.ImageURL != "https://i.scdn.co/image/ab67616d0000b273999" {
		t.Fatalf("expected normalized album art URL, got %+v", snap.Track)
	}
	if snap.VolumePercent != 100 {
		t.Fatalf("expected normalized volume 100, got %d", snap.VolumePercent)
	}
}
