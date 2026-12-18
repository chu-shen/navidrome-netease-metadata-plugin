package main

import (
	"encoding/json"
	"testing"
)

func TestAPIModelsParseLargeIDs(t *testing.T) {
	const searchPayload = `{
		"code": 200,
		"result": {
			"artists": [{"id": 3000000001, "name": "Artist"}],
			"songs": [{
				"id": 3000000002,
				"name": "Song",
				"ar": [{"id": 3000000003, "name": "Guest"}],
				"al": {"id": 3000000004, "name": "Album"}
			}],
			"albums": [{
				"id": 3000000005,
				"name": "Album",
				"artist": {"id": 3000000006, "name": "Artist"}
			}]
		}
	}`
	var search searchResult
	if err := json.Unmarshal([]byte(searchPayload), &search); err != nil {
		t.Fatalf("unmarshal search result with 64-bit IDs: %v", err)
	}
	if got := search.Result.Artists[0].ID; got != 3000000001 {
		t.Errorf("artist ID = %d", got)
	}
	if got := search.Result.Songs[0].ID; got != 3000000002 {
		t.Errorf("song ID = %d", got)
	}
	if got := search.Result.Songs[0].Ar[0].ID; got != 3000000003 {
		t.Errorf("song artist ID = %d", got)
	}
	if got := search.Result.Songs[0].Al.ID; got != 3000000004 {
		t.Errorf("song album ID = %d", got)
	}
	if got := search.Result.Albums[0].ID; got != 3000000005 {
		t.Errorf("album ID = %d", got)
	}
	if got := search.Result.Albums[0].Artist.ID; got != 3000000006 {
		t.Errorf("album artist ID = %d", got)
	}

	const topSongsPayload = `{
		"code": 200,
		"songs": [{
			"id": 2610709610,
			"name": "Song",
			"ar": [{"id": 3000000007, "name": "Guest"}],
			"al": {"id": 3000000008, "name": "Album T"},
			"dt": 210000
		}]
	}`
	var topSongs artistTopSongsV2
	if err := json.Unmarshal([]byte(topSongsPayload), &topSongs); err != nil {
		t.Fatalf("unmarshal top songs with 64-bit IDs: %v", err)
	}
	if len(topSongs.Songs) != 1 || topSongs.Songs[0].ID != 2610709610 {
		t.Fatalf("top song ID = %+v", topSongs.Songs)
	}
	if got := topSongs.Songs[0].Ar[0].ID; got != 3000000007 {
		t.Errorf("top song artist ID = %d", got)
	}
	if got := topSongs.Songs[0].Al.Name; got != "Album T" {
		t.Errorf("top song album = %q", got)
	}
}
