package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
)

type artistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// librarySong is the subset of a Subsonic song object needed for matching,
// ranking and playlist creation.
type librarySong struct {
	ID            string      `json:"id"`
	Title         string      `json:"title"`
	Artist        string      `json:"artist"`
	DisplayArtist string      `json:"displayArtist"`
	Album         string      `json:"album"`
	Duration      int         `json:"duration"`
	Suffix        string      `json:"suffix"`
	BitRate       int         `json:"bitRate"`
	SamplingRate  int         `json:"samplingRate"`
	BitDepth      int         `json:"bitDepth"`
	Artists       []artistRef `json:"artists"`
}

type subsonicError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type searchResult3 struct {
	Song []librarySong `json:"song"`
}

type playlistSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Owner     string `json:"owner"`
	SongCount int    `json:"songCount"`
}

type subsonicPlaylists struct {
	Playlist []playlistSummary `json:"playlist"`
}

type subsonicResponse struct {
	Status        string             `json:"status"`
	Error         *subsonicError     `json:"error"`
	SearchResult3 *searchResult3     `json:"searchResult3"`
	Playlists     *subsonicPlaylists `json:"playlists"`
	Playlist      *playlistSummary   `json:"playlist"`
}

type subsonicEnvelope struct {
	Response subsonicResponse `json:"subsonic-response"`
}

// subsonicAPI invokes Navidrome's in-process Subsonic API as the given allowed
// user. The plugin never talks to the Navidrome HTTP port for library data.
func subsonicAPI(username, endpoint string, params url.Values) (*subsonicResponse, error) {
	if username == "" {
		return nil, fmt.Errorf("empty Navidrome username")
	}
	query := url.Values{}
	for key, values := range params {
		for _, value := range values {
			query.Add(key, value)
		}
	}
	query.Set("u", username)
	raw, err := host.SubsonicAPICall(endpoint + "?" + query.Encode())
	if err != nil {
		return nil, fmt.Errorf("subsonic %s: %w", endpoint, err)
	}
	var envelope subsonicEnvelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return nil, fmt.Errorf("subsonic %s: invalid JSON: %w", endpoint, err)
	}
	response := &envelope.Response
	if response.Status != "ok" {
		if response.Error != nil {
			return nil, fmt.Errorf("subsonic %s: %s (code %d)", endpoint, response.Error.Message, response.Error.Code)
		}
		return nil, fmt.Errorf("subsonic %s: status %q", endpoint, response.Status)
	}
	return response, nil
}

// subsonicAdmin returns the first admin the plugin is allowed to act as.
// Playlist sync uses an admin because only admins can see every same-name
// playlist; Navidrome only exposes users granted in plugin settings.
func subsonicAdmin() (string, error) {
	admins, err := host.UsersGetAdmins()
	if err != nil {
		return "", fmt.Errorf("list allowed Navidrome admins: %w", err)
	}
	for _, user := range admins {
		if user.UserName != "" {
			return user.UserName, nil
		}
	}
	return "", fmt.Errorf("no allowed Navidrome admin; grant an admin user to enable playlist sync")
}

// subsonicUser returns the first allowed admin, otherwise the first allowed
// user. Navidrome only exposes granted users.
func subsonicUser() (string, error) {
	if username, err := subsonicAdmin(); err == nil {
		return username, nil
	}
	users, err := host.UsersGetUsers()
	if err != nil {
		return "", fmt.Errorf("list allowed Navidrome users: %w", err)
	}
	for _, user := range users {
		if user.UserName != "" {
			return user.UserName, nil
		}
	}
	return "", fmt.Errorf("no allowed Navidrome user; assign a user to this plugin in plugin settings")
}

// librarySongsForArtist reads candidate songs from Navidrome's own search API.
// It does not inspect music directories or depend on the plugin's filesystem.
func librarySongsForArtist(username, artistName string) ([]librarySong, error) {
	return librarySongsForQuery(username, artistName, 20000)
}

// librarySongsForQuery reads up to maxSongs matching songs from Navidrome's
// own search API.
func librarySongsForQuery(username, query string, maxSongs int) ([]librarySong, error) {
	const pageSize = 1000
	seen := make(map[string]bool)
	var songs []librarySong
	for offset := 0; offset < maxSongs; {
		limit := pageSize
		if remaining := maxSongs - offset; remaining < limit {
			limit = remaining
		}
		params := url.Values{}
		params.Set("query", query)
		params.Set("artistCount", "0")
		params.Set("albumCount", "0")
		params.Set("songCount", strconv.Itoa(limit))
		params.Set("songOffset", strconv.Itoa(offset))
		response, err := subsonicAPI(username, "search3", params)
		if err != nil {
			return nil, err
		}
		if response.SearchResult3 == nil {
			break
		}
		batch := response.SearchResult3.Song
		added := 0
		for _, song := range batch {
			if song.ID != "" && !seen[song.ID] {
				seen[song.ID] = true
				songs = append(songs, song)
				added++
			}
		}
		if len(batch) < limit || added == 0 {
			break
		}
		offset += len(batch)
	}
	return songs, nil
}

// librarySongsForEntries searches the library by chart title so a track whose
// local credit only names a collaborating artist is still considered.
func librarySongsForEntries(username string, entries []topSongEntry) ([]librarySong, error) {
	const titleSearchLimit = 200
	seenTitle := make(map[string]bool)
	var songs []librarySong
	for _, entry := range entries {
		query := strings.TrimSpace(parseTitle(entry.Title).CoreText)
		if query == "" {
			query = strings.TrimSpace(entry.Title)
		}
		query = composeVoicedKana(query)
		if query == "" || seenTitle[query] {
			continue
		}
		seenTitle[query] = true
		found, err := librarySongsForQuery(username, query, titleSearchLimit)
		if err != nil {
			return songs, err
		}
		songs = append(songs, found...)
	}
	return songs, nil
}
