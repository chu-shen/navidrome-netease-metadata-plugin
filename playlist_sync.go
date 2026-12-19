package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

const playlistNamePrefix = "热门歌曲·"

func configBool(key string, fallback bool) bool {
	raw, ok := pdk.GetConfig(key)
	if !ok {
		return fallback
	}
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}

func syncPlaylistEnabled() bool {
	return configBool("SyncPlaylist", false)
}

func includePartialMatches() bool {
	return configBool("IncludePartialMatches", true)
}

func cleanDisplayName(value string) string {
	var b strings.Builder
	space := false
	for _, r := range value {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// playlistNameForArtist uses a fixed, non-configurable template. Only the
// cleaned artist name is inserted; it is never interpreted as a format string.
func playlistNameForArtist(artist string) (string, error) {
	name := cleanDisplayName(artist)
	if name == "" {
		return "", fmt.Errorf("artist name is empty after cleaning")
	}
	limit := 255 - utf8.RuneCountInString(playlistNamePrefix)
	runes := []rune(name)
	if len(runes) > limit {
		runes = runes[:limit]
		name = strings.TrimSpace(string(runes))
	}
	if name == "" {
		return "", fmt.Errorf("playlist name is empty after cleaning")
	}
	return playlistNamePrefix + name, nil
}

func existingPlaylistPolicy() (string, error) {
	raw, _ := pdk.GetConfig("ExistingPlaylistPolicy")
	policy := strings.ToLower(strings.TrimSpace(raw))
	if policy == "" {
		return "update", nil
	}
	if policy != "update" && policy != "skip" {
		return "", fmt.Errorf("invalid ExistingPlaylistPolicy %q (use update or skip)", raw)
	}
	return policy, nil
}

func uniqueSongIDs(songs []librarySong) []string {
	seen := make(map[string]bool)
	ids := make([]string, 0, len(songs))
	for _, song := range songs {
		if song.ID != "" && !seen[song.ID] {
			seen[song.ID] = true
			ids = append(ids, song.ID)
		}
	}
	return ids
}

func addSongIDs(params url.Values, ids []string) {
	for _, id := range ids {
		params.Add("songId", id)
	}
}

func buildPlaylistComment(artist, scope string, sourceCount, matchedCount int, match topSongMatch, includePartial bool) string {
	name := cleanDisplayName(artist)
	if name == "" {
		name = artist
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · 网易云音乐热门歌曲\n", name)
	b.WriteString("来源：NetEase Cloud Music /artist/top/song\n")
	fmt.Fprintf(&b, "匹配方式：%s\n", matchScopeLabel(scope))
	fmt.Fprintf(&b, "榜单：取 %d 首；写入 %d 首\n", sourceCount, matchedCount)
	if len(match.Partial) > 0 || len(match.Missing) > 0 {
		b.WriteString("\n")
		if len(match.Partial) > 0 {
			status := "已加入歌单，供核对"
			if !includePartial {
				status = "未加入歌单，仅供参考"
			}
			fmt.Fprintf(&b, "部分匹配（%s；#排名｜榜单标题｜本地标题｜本地歌手｜原因）：\n", status)
			for _, item := range match.Partial {
				fmt.Fprintf(&b, "#%d｜%s｜%s｜%s｜%s\n", item.Entry.Rank, item.Entry.Title, item.Song.Title, item.Song.Artist, partialReason(item))
			}
		}
		if len(match.Missing) > 0 {
			if len(match.Partial) > 0 {
				b.WriteString("\n")
			}
			b.WriteString("缺失清单（#排名｜歌名｜歌手｜专辑）\n")
			writeMissingEntries(&b, "完全缺失（本地无该艺术家的任何版本）：", match.Missing)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "生成时间：%s\n", time.Now().Format("2006-01-02 15:04:05 -07:00"))
	b.WriteString("说明：点击“热门歌曲”时由 Navidrome NetEase 插件同步；再次播放会按设置更新。\n")
	return b.String()
}

func partialReason(item partialTopSong) string {
	switch {
	case item.TitlePartial && item.ArtistPartial:
		return "标题/版本、艺术家不完全一致"
	case item.TitlePartial:
		return "标题/版本不完全一致"
	case item.ArtistPartial:
		return "艺术家不完全一致"
	default:
		return "不完全一致"
	}
}

func writeMissingEntries(b *strings.Builder, heading string, entries []topSongEntry) {
	if len(entries) == 0 {
		return
	}
	b.WriteString(heading + "\n")
	for _, entry := range entries {
		fmt.Fprintf(b, "#%d｜%s｜%s｜%s\n", entry.Rank, entry.Title, strings.Join(entry.Artists, " / "), entry.Album)
	}
}

func setPlaylistComment(username, playlistID, comment string) error {
	params := url.Values{}
	params.Set("playlistId", playlistID)
	params.Set("comment", comment)
	if _, err := subsonicAPI(username, "updatePlaylist", params); err != nil {
		return fmt.Errorf("set playlist comment: %w", err)
	}
	return nil
}

// syncTopSongsPlaylist creates or replaces "热门歌曲·{artist}" for the API
// user. It updates only a single, uniquely named playlist owned by that same
// user; a same-name playlist owned by someone else is left untouched.
func syncTopSongsPlaylist(username, artist, comment string, songs []librarySong) (string, error) {
	ids := uniqueSongIDs(songs)
	if len(ids) == 0 {
		return "skipped-empty", nil
	}
	name, err := playlistNameForArtist(artist)
	if err != nil {
		return "", err
	}
	policy, err := existingPlaylistPolicy()
	if err != nil {
		return "", err
	}

	response, err := subsonicAPI(username, "getPlaylists", nil)
	if err != nil {
		return "", err
	}
	var existing []playlistSummary
	if response.Playlists != nil {
		existing = response.Playlists.Playlist
	}
	matches := make([]playlistSummary, 0, 1)
	for _, playlist := range existing {
		if playlist.Name == name {
			matches = append(matches, playlist)
		}
	}

	if len(matches) == 0 {
		params := url.Values{}
		params.Set("name", name)
		addSongIDs(params, ids)
		created, err := subsonicAPI(username, "createPlaylist", params)
		if err != nil {
			return "", fmt.Errorf("create playlist %q: %w", name, err)
		}
		if created.Playlist == nil || created.Playlist.ID == "" {
			return "created", fmt.Errorf("created playlist %q but response has no playlist ID", name)
		}
		if err := setPlaylistComment(username, created.Playlist.ID, comment); err != nil {
			return "created", fmt.Errorf("created playlist %q: %w", name, err)
		}
		return "created", nil
	}
	if policy == "skip" {
		return "skipped-existing", nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("multiple existing playlists named %q; refusing to choose one", name)
	}

	playlist := matches[0]
	if playlist.Owner == "" || !strings.EqualFold(playlist.Owner, username) {
		return "", fmt.Errorf("existing playlist %q is owned by %q, not %q; not modified", name, playlist.Owner, username)
	}

	// Subsonic createPlaylist with playlistId replaces the existing playlist's
	// tracks. It preserves the playlist ID, so clients' playlists stay valid.
	params := url.Values{}
	params.Set("playlistId", playlist.ID)
	addSongIDs(params, ids)
	if _, err := subsonicAPI(username, "createPlaylist", params); err != nil {
		return "", fmt.Errorf("update playlist %q: %w", name, err)
	}
	if err := setPlaylistComment(username, playlist.ID, comment); err != nil {
		return "updated", fmt.Errorf("update playlist %q: %w", name, err)
	}
	return "updated", nil
}
