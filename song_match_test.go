package main

import (
	"strings"
	"testing"

	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
)

func TestParseTitleStripsVersionAndReleaseGroups(t *testing.T) {
	tests := []struct {
		title   string
		base    string
		version string
	}{
		{title: "ありがとう… (Special Edition)", base: "ありがとう", version: "specialedition"},
		{title: "Song (Live) [FLAC]", base: "song", version: "live"},
		{title: "Song - Instrumental", base: "song", version: "instrumental"},
		{title: "Blue:rain -3 nights ver.-", base: "bluerain", version: "3nightsver"},
		{title: "ＡＢＣ・１２３", base: "abc123", version: "original"},
		{title: "The Waves (Original)", base: "thewaves", version: "original"},
		{title: "Song (feat. Guest)", base: "song", version: "original"},
		{title: "Song feat. Guest", base: "song", version: "original"},
		{title: "Song ft. Guest (Live)", base: "song", version: "live"},
		{title: "Song featuring Guest", base: "song", version: "original"},
	}
	for _, test := range tests {
		parts := parseTitle(test.title)
		if parts.Base != test.base || parts.Version != test.version {
			t.Errorf("parseTitle(%q) = base %q version %q, want base %q version %q",
				test.title, parts.Base, parts.Version, test.base, test.version)
		}
	}
}

func TestTitleMatchScore(t *testing.T) {
	source := parseTitle("Song One")
	if got := titleMatchScore(source, parseTitle("song one")); got != 100 {
		t.Fatalf("normalized exact title score = %d, want 100", got)
	}
	if got := titleMatchScore(parseTitle("Song One (Live)"), parseTitle("Song One")); got != 80 {
		t.Fatalf("version-stripped score = %d, want 80", got)
	}
	if got := titleMatchScore(parseTitle("Sakura"), parseTitle("Sakura 桜")); got != 0 {
		t.Fatalf("short partial title score = %d, want 0", got)
	}
	if got := titleMatchScore(parseTitle("花の咲く木"), parseTitle("Hana no Saku Ki 花の咲く木")); got != 65 {
		t.Fatalf("bilingual suffix score = %d, want 65", got)
	}
	if got := titleMatchScore(parseTitle("Love Story"), parseTitle("Story")); got != 0 {
		t.Fatalf("plain English suffix score = %d, want 0", got)
	}
}

func TestTitleMatchComposesCombiningKana(t *testing.T) {
	source := parseTitle("深淵のマーメイト\u3099")
	candidate := parseTitle("深淵のマーメイド")
	if source.Base != "深淵のマーメイド" || candidate.Base != "深淵のマーメイド" {
		t.Fatalf("bases = %q / %q", source.Base, candidate.Base)
	}
	if got := titleMatchScore(source, candidate); got != 100 {
		t.Fatalf("combining kana title score = %d, want 100", got)
	}
	for _, test := range []struct{ in, want string }{
		{"ト\u3099", "ド"},
		{"は\u309A", "ぱ"},
		{"ウ\u3099", "ヴ"},
		{"カ\u3099", "ガ"},
	} {
		if got := composeVoicedKana(test.in); got != test.want {
			t.Errorf("composeVoicedKana(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestTitleMatchAllowsAnnotationOnOneSide(t *testing.T) {
	source := parseTitle("ここにいる (I'm Here)")
	candidate := parseTitle("ここにいる (feat. rionos)")
	if got := titleMatchScore(source, candidate); got != 70 {
		t.Fatalf("annotated title score = %d, want 70", got)
	}
	if source.CoreText != "ここにいる" {
		t.Fatalf("annotated title query = %q, want ここにいる", source.CoreText)
	}
	if got := titleMatchScore(parseTitle("Song (Part 1)"), parseTitle("Song (Part 2)")); got != 0 {
		t.Fatalf("different parenthetical titles scored %d, want 0", got)
	}
}

func TestArtistCreditContains(t *testing.T) {
	tests := []struct {
		name   string
		target string
		want   bool
	}{
		{name: "Main Artist feat. Guest", target: "Guest", want: true},
		{name: "Main Artist (feat. Guest)", target: "Main Artist", want: true},
		{name: "Main Artist / Guest", target: "Guest", want: true},
		{name: "Main Artist、Guest", target: "Guest", want: true},
		{name: "すなお from STAR☆ANIS", target: "STAR☆ANIS", want: true},
		{name: "瀬戸海月(CV.シスター・クレア)", target: "シスター・クレア", want: true},
		{name: "Akira", target: "Kira", want: false},
		{name: "Phone", target: "one", want: false},
		{name: "Ai", target: "Ai", want: false},
	}
	for _, test := range tests {
		if got := artistCreditContains(test.name, test.target); got != test.want {
			t.Errorf("artistCreditContains(%q, %q) = %v, want %v", test.name, test.target, got, test.want)
		}
	}
}

func TestSongMatchesEntryArtists(t *testing.T) {
	tests := []struct {
		name   string
		song   librarySong
		artist []string
		want   bool
	}{
		{name: "from credit", song: librarySong{Artist: "すなお from STAR☆ANIS"}, artist: []string{"STAR☆ANIS"}, want: true},
		{name: "cv credit", song: librarySong{Artist: "瀬戸海月(CV.シスター・クレア)"}, artist: []string{"シスター・クレア"}, want: true},
		{name: "unrelated", song: librarySong{Artist: "Other Singer"}, artist: []string{"Artist"}, want: false},
		{name: "short substring", song: librarySong{Artist: "Akira"}, artist: []string{"Kira"}, want: false},
	}
	for _, test := range tests {
		if got := songMatchesEntryArtists(test.song, test.artist); got != test.want {
			t.Errorf("%s: songMatchesEntryArtists = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestBestPrefersAccurateMatchOverQuality(t *testing.T) {
	entries := []topSongEntry{{Title: "Song", Artists: []string{"Artist"}, DurationMs: 210000}}
	candidates := []librarySong{
		{ID: "exact-mp3", Title: "Song", Artist: "Artist", Duration: 210, Suffix: "mp3", BitRate: 320},
		{ID: "long-flac", Title: "Song", Artist: "Artist", Duration: 400, Suffix: "flac", SamplingRate: 96000, BitDepth: 24},
	}
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", "best", 0, true))
	if len(got) != 1 || got[0] != "exact-mp3" {
		t.Fatalf("best = %v, want accurate duration match exact-mp3", got)
	}
}

func TestBestPrefersMatchingVersionOverDuration(t *testing.T) {
	entries := []topSongEntry{{Title: "Song (Live)", Artists: []string{"Artist"}, DurationMs: 200000}}
	candidates := []librarySong{
		{ID: "live-flac", Title: "Song (Live)", Artist: "Artist", Duration: 240, Suffix: "flac", SamplingRate: 44100, BitDepth: 16},
		{ID: "original-flac", Title: "Song", Artist: "Artist", Duration: 200, Suffix: "flac", SamplingRate: 44100, BitDepth: 16},
	}
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", "best", 0, true))
	if len(got) != 1 || got[0] != "live-flac" {
		t.Fatalf("best = %v, want the same-version candidate live-flac", got)
	}
}

func TestOnlyTrackArtistCreditsCount(t *testing.T) {
	song := librarySong{ID: "other-singer", Title: "Song", Artist: "Other Singer", Artists: []artistRef{{Name: "Other Singer"}}}
	if songHasArtist(song, compact("Artist")) {
		t.Fatal("only track-level performer credits may match the target artist")
	}
}

func TestEntryArtistsCanMatchCollaboratorCredits(t *testing.T) {
	entries := []topSongEntry{{
		Title:      "銀河鉄道のペンギン",
		Artists:    []string{"Yunomi", "Aiobahn"},
		DurationMs: 201600,
	}}
	candidates := []librarySong{
		{ID: "yunomi", Title: "銀河鉄道のペンギン", Artist: "Yunomi", Artists: []artistRef{{Name: "Yunomi"}}, Duration: 202},
		{ID: "other", Title: "銀河鉄道のペンギン", Artist: "Someone Else", Artists: []artistRef{{Name: "Someone Else"}}, Duration: 202},
	}
	match := matchTopSongsToLibrary(entries, candidates, "Aiobahn", "best", 0, true)
	if got := matchIDs(match); len(got) != 1 || got[0] != "yunomi" {
		t.Fatalf("collaborator credit matches = %v, want [yunomi]", got)
	}
	if len(match.Partial) != 1 || match.Partial[0].TitlePartial || !match.Partial[0].ArtistPartial {
		t.Fatalf("collaborator credit should be artist-partial: %+v", match.Partial)
	}
}

func TestAiobahnTopSongVariantsMatch(t *testing.T) {
	entries := []topSongEntry{
		{Title: "深淵のマーメイト\u3099", Artists: []string{"Aiobahn", "YUC’e"}, DurationMs: 178699},
		{Title: "ここにいる (I'm Here)", Artists: []string{"Aiobahn", "rionos"}, DurationMs: 249523},
	}
	candidates := []librarySong{
		{
			ID:       "mermaid",
			Title:    "深淵のマーメイド",
			Artist:   "Aiobahn • YUC'e",
			Artists:  []artistRef{{Name: "Aiobahn"}, {Name: "YUC'e"}},
			Duration: 179,
		},
		{
			ID:       "here",
			Title:    "ここにいる (feat. rionos)",
			Artist:   "Aiobahn",
			Artists:  []artistRef{{Name: "Aiobahn"}},
			Duration: 250,
		},
	}
	match := matchTopSongsToLibrary(entries, candidates, "Aiobahn", "best", 0, true)
	got := matchIDs(match)
	if len(got) != 2 || got[0] != "mermaid" || got[1] != "here" {
		t.Fatalf("Aiobahn variant matches = %v, want [mermaid here]", got)
	}
	if len(match.Partial) != 1 || match.Partial[0].Song.ID != "here" || !match.Partial[0].TitlePartial || match.Partial[0].ArtistPartial {
		t.Fatalf("only the annotated title should be partial: %+v", match.Partial)
	}
}

func TestKiraPataShiningMatchesFromCredit(t *testing.T) {
	entries := []topSongEntry{{
		Title:      "Kira・pata・shining (Aiobahn Ver.)",
		Artists:    []string{"Aiobahn", "STAR☆ANIS"},
		DurationMs: 255036,
	}}
	candidates := []librarySong{
		{ID: "disc2", Title: "Kira.pata.shining", Artist: "すなお from STAR☆ANIS", Duration: 128},
		{ID: "disc6", Title: "Kira.pata.shining", Artist: "すなお from STAR☆ANIS", Duration: 232},
	}
	match := matchTopSongsToLibrary(entries, candidates, "Aiobahn", "best", 0, true)
	got := matchIDs(match)
	if len(got) != 1 || got[0] != "disc6" {
		t.Fatalf("Kira.pata.shining matches = %v, want [disc6]", got)
	}
	if len(match.Partial) != 1 || !match.Partial[0].TitlePartial || !match.Partial[0].ArtistPartial {
		t.Fatalf("Kira.pata.shining should be title- and artist-partial: %+v", match.Partial)
	}
	if query := parseTitle(entries[0].Title).CoreText; query != "Kira・pata・shining" {
		t.Fatalf("Kira.pata.shining title query = %q", query)
	}
}

func TestPetricoreMatchesCharacterCredit(t *testing.T) {
	entries := []topSongEntry{{
		Title:      "ペトリコールを渡って (Prod. Aiobahn)",
		Artists:    []string{"電音部", "Aiobahn", "シスター・クレア"},
		DurationMs: 242764,
	}}
	candidates := []librarySong{{
		ID:       "petricore",
		Title:    "ペトリコールを渡って (Prod.Aiobahn)",
		Artist:   "瀬戸海月(CV.シスター・クレア)",
		Duration: 243,
	}}
	match := matchTopSongsToLibrary(entries, candidates, "Aiobahn", "best", 0, true)
	got := matchIDs(match)
	if len(got) != 1 || got[0] != "petricore" {
		t.Fatalf("petricore matches = %v, want [petricore]", got)
	}
	if len(match.Partial) != 1 || match.Partial[0].TitlePartial || !match.Partial[0].ArtistPartial {
		t.Fatalf("petricore should be artist-partial only: %+v", match.Partial)
	}
}

func TestFeaturedSuffixUnicodeOffsets(t *testing.T) {
	// U+212A (KELVIN SIGN) lowercases to ASCII 'k', changing byte length.
	parts := parseTitle("K Song feat. Guest")
	if parts.Base != "ksong" {
		t.Fatalf("base = %q, want ksong", parts.Base)
	}
}

func scopeTestCase() ([]topSongEntry, []librarySong) {
	entries := []topSongEntry{
		{Title: "Song", Artists: []string{"Artist"}, DurationMs: 210000},
		{Title: "Song (Live)", Artists: []string{"Artist"}, DurationMs: 200000},
	}
	candidates := []librarySong{
		{ID: "original-flac", Title: "Song", Artist: "Artist", Duration: 210, Suffix: "flac", SamplingRate: 96000, BitDepth: 24},
		{ID: "original-mp3", Title: "Song", Artist: "Artist", Duration: 210, Suffix: "mp3", BitRate: 320},
		{ID: "live-flac", Title: "Song (Live)", Artist: "Artist", Duration: 200, Suffix: "flac", SamplingRate: 44100, BitDepth: 16},
		{ID: "live-mp3", Title: "Song (Live)", Artist: "Artist", Duration: 200, Suffix: "mp3", BitRate: 192},
		{ID: "remix-flac", Title: "Song (Remix)", Artist: "Artist", Duration: 220, Suffix: "flac", SamplingRate: 44100, BitDepth: 16},
		{ID: "wrong-artist", Title: "Song", Artist: "Someone Else", Duration: 210, Suffix: "flac"},
	}
	return entries, candidates
}

func matchIDs(matches topSongMatch) []string {
	ids := make([]string, 0, len(matches.Songs))
	for _, song := range matches.Songs {
		ids = append(ids, song.ID)
	}
	return ids
}

func TestMatchScopeBest(t *testing.T) {
	entries, candidates := scopeTestCase()
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", "best", 0, true))
	want := []string{"original-flac", "live-flac"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("best = %v, want %v", got, want)
	}
}

func TestMatchScopeAll(t *testing.T) {
	entries, candidates := scopeTestCase()
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", "all", 0, true))
	want := []string{"original-flac", "live-flac", "original-mp3", "remix-flac", "live-mp3"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("all = %v, want %v", got, want)
	}
}

func TestMatchScopeAllKeepsOneMatchPerEntryBeforeCopies(t *testing.T) {
	entries := []topSongEntry{
		{Title: "Song A", Artists: []string{"Artist"}, DurationMs: 200000},
		{Title: "Song B", Artists: []string{"Artist"}, DurationMs: 200000},
		{Title: "Song C", Artists: []string{"Artist"}, DurationMs: 200000},
	}
	candidates := []librarySong{
		{ID: "a1", Title: "Song A", Artist: "Artist", Duration: 200},
		{ID: "a2", Title: "Song A (Live)", Artist: "Artist", Duration: 200},
		{ID: "a3", Title: "Song A (Remix)", Artist: "Artist", Duration: 200},
		{ID: "b1", Title: "Song B", Artist: "Artist", Duration: 200},
		{ID: "c1", Title: "Song C", Artist: "Artist", Duration: 200},
	}
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", "all", 3, true))
	if want := []string{"a1", "b1", "c1"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("all = %v, want every entry's best match %v", got, want)
	}
}

func TestMatchScopeAllGroupsVersionsTogether(t *testing.T) {
	entries := []topSongEntry{
		{Title: "Song A", Artists: []string{"Artist"}, DurationMs: 200000},
		{Title: "Song B", Artists: []string{"Artist"}, DurationMs: 200000},
		{Title: "Song A (Live)", Artists: []string{"Artist"}, DurationMs: 200000},
	}
	candidates := []librarySong{
		{ID: "a1", Title: "Song A", Artist: "Artist", Duration: 200},
		{ID: "a2", Title: "Song A (Live)", Artist: "Artist", Duration: 200},
		{ID: "a3", Title: "Song A (Remix)", Artist: "Artist", Duration: 200},
		{ID: "b1", Title: "Song B", Artist: "Artist", Duration: 200},
	}
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", "all", 0, true))
	want := []string{"a1", "a2", "a3", "b1"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("all = %v, want versions grouped by work %v", got, want)
	}
}

func TestMatchScopeDefaultsToBest(t *testing.T) {
	entries, candidates := scopeTestCase()
	got := matchIDs(matchTopSongsToLibrary(entries, candidates, "Artist", normalizeMatchScope(""), 0, true))
	want := []string{"original-flac", "live-flac"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("default scope = %v, want %v", got, want)
	}
}

func TestPlaylistNameIsFixedAndSanitized(t *testing.T) {
	got, err := playlistNameForArtist("  Bad\nArtist\tName  ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "热门歌曲·Bad Artist Name" {
		t.Fatalf("playlist name = %q", got)
	}
}

func TestPlaylistCommentContainsBasics(t *testing.T) {
	entries, candidates := scopeTestCase()
	matches := matchTopSongsToLibrary(entries, candidates, "Artist", "all", 0, true)
	comment := buildPlaylistComment("Artist", "all", len(entries), len(matches.Songs), matches, true)
	for _, expected := range []string{"Artist", "NetEase Cloud Music", "匹配方式：all", "写入 5 首", "生成时间："} {
		if !strings.Contains(comment, expected) {
			t.Errorf("comment missing %q:\n%s", expected, comment)
		}
	}
}

func TestPlaylistCommentListsMissingSongs(t *testing.T) {
	entries := []topSongEntry{
		{Rank: 1, Title: "Found", Artists: []string{"Artist"}, Album: "Album F", DurationMs: 200000},
		{Rank: 2, Title: "Gone", Artists: []string{"Artist", "Guest"}, Album: "Album G", DurationMs: 200000},
		{Rank: 3, Title: "Other (Live)", Artists: []string{"Artist"}, Album: "Album O", DurationMs: 200000},
	}
	candidates := []librarySong{
		{ID: "found", Title: "Found", Artist: "Artist", Duration: 200},
		{ID: "other", Title: "Other", Artist: "Artist", Duration: 200},
	}
	match := matchTopSongsToLibrary(entries, candidates, "Artist", "best", 0, true)
	if len(match.Partial) != 1 || match.Partial[0].Song.ID != "other" || !match.Partial[0].TitlePartial || match.Partial[0].ArtistPartial {
		t.Fatalf("partial matches = %+v, want only the other-version song", match.Partial)
	}
	if len(match.Missing) != 1 || match.Missing[0].Title != "Gone" {
		t.Fatalf("missing entries = %+v, want Gone", match.Missing)
	}
	comment := buildPlaylistComment("Artist", "best", len(entries), len(match.Songs), match, true)
	for _, expected := range []string{
		"缺失清单（#排名｜歌名｜歌手｜专辑）",
		"完全缺失（本地无该艺术家的任何版本）：\n#2｜Gone｜Artist / Guest｜Album G\n",
		"部分匹配（已加入歌单，供核对；#排名｜榜单标题｜本地标题｜本地歌手｜原因）：\n#3｜Other (Live)｜Other｜Artist｜标题/版本不完全一致\n",
	} {
		if !strings.Contains(comment, expected) {
			t.Errorf("comment missing %q:\n%s", expected, comment)
		}
	}
	if strings.Contains(comment, "#1 Found") {
		t.Errorf("matched entry listed as missing:\n%s", comment)
	}
}

func TestExcludePartialMatches(t *testing.T) {
	entries := []topSongEntry{
		{Rank: 1, Title: "Strict", Artists: []string{"Artist"}, DurationMs: 200000},
		{Rank: 2, Title: "Annotated (Live)", Artists: []string{"Artist"}, DurationMs: 200000},
		{Rank: 3, Title: "Gone", Artists: []string{"Artist"}, DurationMs: 200000},
	}
	candidates := []librarySong{
		{ID: "strict", Title: "Strict", Artist: "Artist", Duration: 200},
		{ID: "partial", Title: "Annotated", Artist: "Artist", Duration: 200},
	}
	included := matchTopSongsToLibrary(entries, candidates, "Artist", "best", 0, true)
	if got := matchIDs(included); strings.Join(got, ",") != "strict,partial" {
		t.Fatalf("included matches = %v, want [strict partial]", got)
	}
	excluded := matchTopSongsToLibrary(entries, candidates, "Artist", "best", 0, false)
	if got := matchIDs(excluded); strings.Join(got, ",") != "strict" {
		t.Fatalf("excluded partial matches = %v, want [strict]", got)
	}
	if len(excluded.Partial) != 1 || excluded.Partial[0].Song.ID != "partial" {
		t.Fatalf("excluded partial list = %+v, want the partial candidate for review", excluded.Partial)
	}
	comment := buildPlaylistComment("Artist", "best", len(entries), len(excluded.Songs), excluded, false)
	if !strings.Contains(comment, "部分匹配（未加入歌单，仅供参考；") || !strings.Contains(comment, "#2｜Annotated (Live)｜Annotated｜Artist｜标题/版本不完全一致") {
		t.Fatalf("comment does not explain the excluded partial match:\n%s", comment)
	}
}

func TestTopSongsWithNonPositiveCountReturnsNothing(t *testing.T) {
	provider := &neteaseMetadataProvider{}
	for _, count := range []int32{0, -1} {
		response, err := provider.GetArtistTopSongs(metadata.TopSongsRequest{Name: "Artist", Count: count})
		if err != nil || response != nil {
			t.Errorf("GetArtistTopSongs(count=%d) = (%v, %v), want (nil, nil)", count, response, err)
		}
	}
}
