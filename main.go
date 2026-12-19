package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

var (
	_ metadata.ArtistURLProvider       = (*neteaseMetadataProvider)(nil)
	_ metadata.ArtistBiographyProvider = (*neteaseMetadataProvider)(nil)
	_ metadata.ArtistImagesProvider    = (*neteaseMetadataProvider)(nil)
	_ metadata.ArtistTopSongsProvider  = (*neteaseMetadataProvider)(nil)
	_ metadata.AlbumInfoProvider       = (*neteaseMetadataProvider)(nil)
	_ metadata.AlbumImagesProvider     = (*neteaseMetadataProvider)(nil)
)

const httpTimeoutMs int32 = 15000

var (
	ErrNotFound    = errors.New("netease: not found")
	ErrInvalidCode = errors.New("netease: invalid response code")
)

// baseURL returns the one explicitly configured NeteaseCloudMusicApi
// compatible base URL. There are deliberately no built-in mirrors, rotation or
// failover: an unset or unreachable API URL is a configuration error.
func baseURL() string {
	raw, _ := pdk.GetConfig("APIUrls")
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func httpGetJSON(rawURL string, target any) error {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return fmt.Errorf("invalid NetEase API URL %q", rawURL)
	}
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method:    "GET",
		URL:       rawURL,
		TimeoutMs: httpTimeoutMs,
		Headers: map[string]string{
			"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36 Edg/129.0.0.0",
			"Origin":     "https://music.163.com",
			"Referer":    "https://music.163.com",
		},
	})
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("http status %d", resp.StatusCode)
	}
	if err := json.Unmarshal(resp.Body, target); err != nil {
		return fmt.Errorf("json decode: %w", err)
	}
	return nil
}

type searchResult struct {
	Result struct {
		Artists     []neteaseArtist `json:"artists"`
		ArtistCount int             `json:"artistCount"`
		Songs       []neteaseSong   `json:"songs"`
		SongCount   int             `json:"songCount"`
		Albums      []neteaseAlbum  `json:"albums"`
		AlbumCount  int             `json:"albumCount"`
	} `json:"result"`
	Code int `json:"code"`
}

type neteaseArtist struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	PicURL    string   `json:"picUrl"`
	Img1v1URL string   `json:"img1v1Url"`
	Alias     []string `json:"alias"`
	Trans     string   `json:"trans"`
	BriefDesc string   `json:"briefDesc"`
}

type neteaseSong struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Ar   []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"ar"`
	Al struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		PicURL string `json:"picUrl"`
	} `json:"al"`
	Dt int `json:"dt"`
}

type neteaseAlbum struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	PicURL     string `json:"picUrl"`
	BlurPicURL string `json:"blurPicUrl"`
	Artist     struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"artist"`
	Description string `json:"description"`
}

type artistDetail struct {
	Data struct {
		Artist neteaseArtist `json:"artist"`
	} `json:"data"`
	Code int `json:"code"`
}

type artistDesc struct {
	BriefDesc    string `json:"briefDesc"`
	Introduction []struct {
		Ti  string `json:"ti"`
		Txt string `json:"txt"`
	} `json:"introduction"`
	Code int `json:"code"`
}

type artistTopSongsV2 struct {
	Songs []neteaseSong `json:"songs"`
	More  bool          `json:"more"`
	Code  int           `json:"code"`
}

type albumDetail struct {
	Album neteaseAlbum  `json:"album"`
	Songs []neteaseSong `json:"songs"`
	Code  int           `json:"code"`
}

type neteaseMetadataProvider struct{}

func (p *neteaseMetadataProvider) GetArtistURL(req metadata.ArtistRequest) (*metadata.ArtistURLResponse, error) {
	artists, err := p.searchArtists(req.Name, 1)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			pdk.Log(pdk.LogDebug, "netease: GetArtistURL not found")
			return nil, nil
		}
		return nil, fmt.Errorf("search NetEase artist: %w", err)
	}
	if len(artists) == 0 {
		pdk.Log(pdk.LogDebug, "netease: GetArtistURL search failed: "+fmt.Sprint(err))
		return nil, nil
	}
	u := fmt.Sprintf("https://music.163.com/#/artist?id=%d", artists[0].ID)
	pdk.Log(pdk.LogDebug, "netease: GetArtistURL success: "+u)
	return &metadata.ArtistURLResponse{URL: u}, nil
}

func (p *neteaseMetadataProvider) GetArtistBiography(req metadata.ArtistRequest) (*metadata.ArtistBiographyResponse, error) {
	artists, err := p.searchArtists(req.Name, 1)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			pdk.Log(pdk.LogDebug, "netease: GetArtistBiography not found")
			return nil, nil
		}
		return nil, fmt.Errorf("search NetEase artist: %w", err)
	}
	if len(artists) == 0 {
		pdk.Log(pdk.LogDebug, "netease: GetArtistBiography search failed: "+fmt.Sprint(err))
		return nil, nil
	}

	var desc artistDesc
	descURL := fmt.Sprintf("%s/artist/desc?id=%s", baseURL(), url.QueryEscape(strconv.FormatInt(artists[0].ID, 10)))
	pdk.Log(pdk.LogDebug, "netease: fetching biography: "+descURL)
	if err := httpGetJSON(descURL, &desc); err != nil {
		pdk.Log(pdk.LogDebug, "netease: /artist/desc failed: "+fmt.Sprint(err))
		return nil, fmt.Errorf("fetch NetEase artist desc: %w", err)
	}
	pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: /artist/desc code=%d briefDesc=%q", desc.Code, desc.BriefDesc))
	if desc.Code != 200 {
		return nil, fmt.Errorf("%w: artist/desc code %d", ErrInvalidCode, desc.Code)
	}

	var bio strings.Builder
	if desc.BriefDesc != "" {
		bio.WriteString(htmlEscape(desc.BriefDesc))
	}
	for _, intro := range desc.Introduction {
		if intro.Ti != "" {
			bio.WriteString("<br><br><b>")
			bio.WriteString(htmlEscape(intro.Ti))
			bio.WriteString("</b><br>")
		}
		if intro.Txt != "" {
			text := htmlEscape(intro.Txt)
			text = strings.ReplaceAll(text, "\\n", "<br>")
			text = strings.ReplaceAll(text, "\n", "<br>")
			bio.WriteString(text)
		}
	}

	result := strings.TrimSpace(bio.String())
	if result == "" {
		pdk.Log(pdk.LogDebug, "netease: GetArtistBiography empty result")
		return nil, nil
	}
	pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: GetArtistBiography success, %d chars", len(result)))
	return &metadata.ArtistBiographyResponse{Biography: result}, nil
}

// fetchArtistTopSongEntries fetches the raw NetEase chart without trying to
// match it to library songs yet. It keeps the NetEase song names, all credited
// artists and millisecond durations for the matching/scoring stage.
func (p *neteaseMetadataProvider) fetchArtistTopSongEntries(name string, count int) ([]topSongEntry, error) {
	artists, err := p.searchArtists(name, 1)
	if err != nil {
		return nil, err
	}
	if len(artists) == 0 {
		return nil, nil
	}

	var topSongs artistTopSongsV2
	topURL := fmt.Sprintf("%s/artist/top/song?id=%s", baseURL(), url.QueryEscape(strconv.FormatInt(artists[0].ID, 10)))
	if err := httpGetJSON(topURL, &topSongs); err != nil {
		return nil, err
	}
	if topSongs.Code != 200 {
		return nil, fmt.Errorf("%w: /artist/top/song code %d", ErrInvalidCode, topSongs.Code)
	}
	if len(topSongs.Songs) == 0 {
		return nil, nil
	}

	if count > len(topSongs.Songs) {
		count = len(topSongs.Songs)
	}

	entries := make([]topSongEntry, 0, count)
	for index, s := range topSongs.Songs[:count] {
		artistNames := make([]string, 0, len(s.Ar))
		for _, ar := range s.Ar {
			artistNames = append(artistNames, ar.Name)
		}
		entries = append(entries, topSongEntry{
			Rank:       index + 1,
			Title:      s.Name,
			Artists:    artistNames,
			Album:      s.Al.Name,
			DurationMs: s.Dt,
		})
	}

	return entries, nil
}

func (p *neteaseMetadataProvider) GetArtistTopSongs(req metadata.TopSongsRequest) (*metadata.TopSongsResponse, error) {
	count := int(req.Count)
	if count <= 0 {
		return nil, nil
	}
	entries, err := p.fetchArtistTopSongEntries(req.Name, count)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			pdk.Log(pdk.LogDebug, "netease: GetArtistTopSongs not found: "+fmt.Sprint(err))
			return nil, nil
		}
		pdk.Log(pdk.LogError, "netease: GetArtistTopSongs fetch failed: "+fmt.Sprint(err))
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}

	original := make([]metadata.SongRef, 0, len(entries))
	for _, entry := range entries {
		original = append(original, metadata.SongRef{
			Name:     entry.Title,
			Artist:   strings.Join(entry.Artists, ", "),
			Duration: float32(entry.DurationMs) / 1000,
		})
	}

	username, err := subsonicUser()
	if err != nil {
		pdk.Log(pdk.LogError, "netease: library matching skipped: "+err.Error())
		return &metadata.TopSongsResponse{Songs: original}, nil
	}
	candidates, err := librarySongsForArtist(username, req.Name)
	if err != nil {
		pdk.Log(pdk.LogError, "netease: library matching skipped: "+err.Error())
		return &metadata.TopSongsResponse{Songs: original}, nil
	}
	scope := matchScope()
	result := matchTopSongsToLibrary(entries, candidates, req.Name, scope, count)
	if len(result.Missing) > 0 || len(result.OtherVersionsOnly) > 0 {
		gaps := make([]topSongEntry, 0, len(result.Missing)+len(result.OtherVersionsOnly))
		gaps = append(gaps, result.Missing...)
		gaps = append(gaps, result.OtherVersionsOnly...)
		extra, titleErr := librarySongsForEntries(username, gaps)
		if titleErr != nil {
			pdk.Log(pdk.LogError, "netease: title search failed: "+titleErr.Error())
		}
		if len(extra) > 0 {
			candidates = append(candidates, extra...)
			result = matchTopSongsToLibrary(entries, candidates, req.Name, scope, count)
		}
	}
	matched := result.Songs
	if len(matched) == 0 {
		pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: no library matches for %q; returning original top songs", req.Name))
		return &metadata.TopSongsResponse{Songs: original}, nil
	}

	if syncPlaylistEnabled() {
		admin, adminErr := subsonicAdmin()
		if adminErr != nil {
			pdk.Log(pdk.LogError, "netease: playlist sync skipped: "+adminErr.Error())
		} else {
			comment := buildPlaylistComment(req.Name, scope, len(entries), len(matched), result)
			action, err := syncTopSongsPlaylist(admin, req.Name, comment, matched)
			if err != nil {
				pdk.Log(pdk.LogError, "netease: playlist sync failed: "+err.Error())
			} else {
				pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: hot playlist %q: %s (%d tracks)", req.Name, action, len(matched)))
			}
		}
	}

	songs := make([]metadata.SongRef, 0, len(matched))
	for _, song := range matched {
		songs = append(songs, metadata.SongRef{
			ID:       song.ID,
			Name:     song.Title,
			Artist:   song.Artist,
			Duration: float32(song.Duration),
		})
	}
	pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: matched %d/%d top songs in the library for %q", len(matched), len(entries), req.Name))
	return &metadata.TopSongsResponse{Songs: songs}, nil
}

func (p *neteaseMetadataProvider) GetArtistImages(req metadata.ArtistRequest) (*metadata.ArtistImagesResponse, error) {
	artists, err := p.searchArtists(req.Name, 1)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			pdk.Log(pdk.LogDebug, "netease: GetArtistImages not found")
			return nil, nil
		}
		return nil, fmt.Errorf("search NetEase artist: %w", err)
	}
	if len(artists) == 0 {
		pdk.Log(pdk.LogDebug, "netease: GetArtistImages search failed: "+fmt.Sprint(err))
		return nil, nil
	}

	artist := artists[0]
	picURL := artist.PicURL
	img1v1URL := artist.Img1v1URL

	pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: artist picUrl=%q img1v1Url=%q", picURL, img1v1URL))

	var detailErr error
	if picURL == "" {
		var detail artistDetail
		detURL := fmt.Sprintf("%s/artist/detail?id=%s", baseURL(), url.QueryEscape(strconv.FormatInt(artist.ID, 10)))
		if err := httpGetJSON(detURL, &detail); err != nil {
			detailErr = fmt.Errorf("fetch NetEase artist detail: %w", err)
		} else if detail.Code != 200 {
			detailErr = fmt.Errorf("%w: artist/detail code %d", ErrInvalidCode, detail.Code)
		} else if detail.Data.Artist.PicURL != "" {
			picURL = detail.Data.Artist.PicURL
		}
	}

	var images []metadata.ImageInfo
	if picURL != "" {
		images = append(images, metadata.ImageInfo{URL: picURL, Size: 640})
	}
	if img1v1URL != "" && img1v1URL != picURL {
		images = append(images, metadata.ImageInfo{URL: img1v1URL, Size: 300})
	}

	if len(images) == 0 {
		if detailErr != nil {
			return nil, detailErr
		}
		pdk.Log(pdk.LogDebug, "netease: GetArtistImages no images")
		return nil, nil
	}
	return &metadata.ArtistImagesResponse{Images: images}, nil
}

func (p *neteaseMetadataProvider) GetAlbumInfo(req metadata.AlbumRequest) (*metadata.AlbumInfoResponse, error) {
	albums, err := p.searchAlbums(req.Name, 1)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("search NetEase album: %w", err)
	}
	if len(albums) == 0 {
		return nil, nil
	}

	var detail albumDetail
	detURL := fmt.Sprintf("%s/album?id=%s", baseURL(), url.QueryEscape(strconv.FormatInt(albums[0].ID, 10)))
	if err := httpGetJSON(detURL, &detail); err != nil {
		return nil, fmt.Errorf("fetch NetEase album: %w", err)
	}
	if detail.Code != 200 {
		return nil, fmt.Errorf("%w: album code %d", ErrInvalidCode, detail.Code)
	}

	album := detail.Album
	return &metadata.AlbumInfoResponse{
		Name:        album.Name,
		Description: album.Description,
		URL:         fmt.Sprintf("https://music.163.com/#/album?id=%d", album.ID),
	}, nil
}

func (p *neteaseMetadataProvider) GetAlbumImages(req metadata.AlbumRequest) (*metadata.AlbumImagesResponse, error) {
	albums, err := p.searchAlbums(req.Name, 1)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("search NetEase album: %w", err)
	}
	if len(albums) == 0 {
		return nil, nil
	}

	album := albums[0]
	var images []metadata.ImageInfo
	if album.PicURL != "" {
		images = append(images, metadata.ImageInfo{URL: album.PicURL, Size: 640})
	}
	if album.BlurPicURL != "" && album.BlurPicURL != album.PicURL {
		images = append(images, metadata.ImageInfo{URL: album.BlurPicURL, Size: 300})
	}

	if len(images) == 0 {
		return nil, nil
	}
	return &metadata.AlbumImagesResponse{Images: images}, nil
}

func (p *neteaseMetadataProvider) searchArtists(name string, limit int) ([]neteaseArtist, error) {
	var result searchResult
	sURL := fmt.Sprintf("%s/cloudsearch?keywords=%s&type=100&limit=%d",
		baseURL(), url.QueryEscape(name), limit)
	pdk.Log(pdk.LogDebug, "netease: searching artist: "+sURL)
	if err := httpGetJSON(sURL, &result); err != nil {
		pdk.Log(pdk.LogDebug, "netease: search request failed: "+fmt.Sprint(err))
		return nil, err
	}
	pdk.Log(pdk.LogDebug, fmt.Sprintf("netease: search code=%d hits=%d", result.Code, len(result.Result.Artists)))
	if result.Code != 200 {
		return nil, fmt.Errorf("%w: code %d", ErrInvalidCode, result.Code)
	}
	if len(result.Result.Artists) == 0 {
		return nil, ErrNotFound
	}
	return result.Result.Artists, nil
}

func (p *neteaseMetadataProvider) searchAlbums(name string, limit int) ([]neteaseAlbum, error) {
	var result searchResult
	sURL := fmt.Sprintf("%s/cloudsearch?keywords=%s&type=10&limit=%d",
		baseURL(), url.QueryEscape(name), limit)
	if err := httpGetJSON(sURL, &result); err != nil {
		return nil, err
	}
	if result.Code != 200 {
		return nil, fmt.Errorf("%w: code %d", ErrInvalidCode, result.Code)
	}
	if len(result.Result.Albums) == 0 {
		return nil, ErrNotFound
	}
	return result.Result.Albums, nil
}

func htmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func init() {
	impl := &neteaseMetadataProvider{}
	metadata.Register(impl)
}

func main() {}
