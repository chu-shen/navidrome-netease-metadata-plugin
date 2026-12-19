package main

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

const defaultMatchScope = "best"

var matchScopeLabels = map[string]string{
	"best": "best（每个榜单项取最佳一首）",
	"all":  "all（加入同作品的其它匹配版本和副本，最多到请求上限）",
}

// topSongEntry is one NetEase chart row before library matching.
type topSongEntry struct {
	Rank       int
	Title      string
	Artists    []string
	Album      string
	DurationMs int
}

// topSongMatch is the result of matching chart rows to library songs. Partial
// holds the chosen non-strict match for rows without a strict match. Unmatched
// holds rows without a strict candidate so callers can retry a title search.
type topSongMatch struct {
	Songs     []librarySong
	Missing   []topSongEntry
	Partial   []partialTopSong
	Unmatched []topSongEntry
}

type partialTopSong struct {
	Entry         topSongEntry
	Song          librarySong
	TitlePartial  bool
	ArtistPartial bool
}

type titleParts struct {
	Raw      string
	Base     string
	Version  string
	Core     string
	CoreText string
}

func normalizeMatchScope(value string) string {
	scope := strings.ToLower(strings.TrimSpace(value))
	if scope == "" {
		return defaultMatchScope
	}
	if _, ok := matchScopeLabels[scope]; ok {
		return scope
	}
	pdk.Log(pdk.LogError, "netease: invalid MatchScope "+value+"; using "+defaultMatchScope)
	return defaultMatchScope
}

func matchScope() string {
	raw, _ := pdk.GetConfig("MatchScope")
	return normalizeMatchScope(raw)
}

func matchScopeLabel(scope string) string {
	if label, ok := matchScopeLabels[scope]; ok {
		return label
	}
	return scope
}

func normalizeText(value string) string {
	if strings.ContainsAny(value, "\u3099\u309A") {
		value = composeVoicedKana(value)
	}
	var b strings.Builder
	for _, r := range value {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func compact(value string) string {
	var b strings.Builder
	for _, r := range normalizeText(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	kanaDakuten    = map[rune]rune{}
	kanaHandakuten = map[rune]rune{}
)

func init() {
	addKanaPairs(kanaDakuten, "かきくけこさしすせそたちつてとはひふへほう", "がぎぐげござじずぜぞだぢづでどばびぶべぼゔ")
	addKanaPairs(kanaDakuten, "カキクケコサシスセソタチツテトハヒフヘホウ", "ガギグゲゴザジズゼゾダヂヅデドバビブベボヴ")
	addKanaPairs(kanaDakuten, "ワヰヱヲヽゝ", "ヷヸヹヺヾゞ")
	addKanaPairs(kanaHandakuten, "はひふへほ", "ぱぴぷぺぽ")
	addKanaPairs(kanaHandakuten, "ハヒフヘホ", "パピプペポ")
}

func addKanaPairs(target map[rune]rune, bases, composed string) {
	baseRunes := []rune(bases)
	composedRunes := []rune(composed)
	for i, base := range baseRunes {
		target[base] = composedRunes[i]
	}
}

// composeVoicedKana turns kana written as a base plus a combining voiced sound
// mark into the precomposed form used by most taggers: ト + U+3099 -> ド.
func composeVoicedKana(value string) string {
	runes := []rune(value)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		if i+1 < len(runes) {
			var composed rune
			var ok bool
			switch runes[i+1] {
			case '\u3099':
				composed, ok = kanaDakuten[runes[i]]
			case '\u309A':
				composed, ok = kanaHandakuten[runes[i]]
			}
			if ok {
				b.WriteRune(composed)
				i++
				continue
			}
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

// Markers that identify a trailing bracket group as a version/edition rather
// than part of the work title. Exact title matching is still tried first.
var titleVersionMarkers = []string{
	"live", "ライブ", "concert", "tour", "version", "ver.", "ver ", "ver-",
	"remix", "re-mix", "リミックス", "remaster", "リマスター", "edit", "edition",
	"mix", "arrange", "arranged", "アレンジ", "acoustic", "instrumental", "inst.",
	"インスト", "off vocal", "off-vocal", "オフボーカル", "karaoke", "カラオケ",
	"tv size", "tv-size", "short", "long", "m@ster", "mono", "stereo", "original",
	"piano", "reprise", "demo", "ver．",
}

var releaseTagMarkers = []string{
	"flac", "mp3", "wav", "ape", "alac", "m4a", "lossless", "24bit", "16bit",
	"96khz", "48khz", "441khz", "hires", "webrip", "cue", "log",
}

func containsAny(value string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

func isFeaturedGroup(inner string) bool {
	lower := strings.TrimSpace(strings.ToLower(inner))
	for _, prefix := range []string{"feat.", "feat ", "ft.", "ft ", "featuring "} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func canonicalVersionLabel(label string) string {
	key := compact(label)
	if key == "" || key == "original" || key == "originalver" || key == "originalversion" || key == "originalmix" {
		return ""
	}
	switch key {
	case "inst", "instrumental", "インスト", "インストゥルメンタル":
		return "instrumental"
	case "offvocal", "オフボーカル":
		return "offvocal"
	case "originalkaraoke", "karaoke", "カラオケ", "オリジナルカラオケ":
		return "karaoke"
	}
	return strings.ReplaceAll(key, "version", "ver")
}

func classifyBracketGroup(inner string) (bool, string) {
	lower := strings.ToLower(inner)
	if isFeaturedGroup(lower) {
		return true, ""
	}
	if containsAny(lower, titleVersionMarkers) {
		return true, canonicalVersionLabel(lower)
	}
	compactTag := strings.NewReplacer(" ", "", "-", "", "_", "", ".", "").Replace(lower)
	for _, marker := range releaseTagMarkers {
		if compactTag == marker {
			return true, ""
		}
	}
	return false, ""
}

func popTrailingBracketGroup(text string) (string, string, bool) {
	runes := []rune(text)
	if len(runes) == 0 {
		return text, "", false
	}
	last := runes[len(runes)-1]
	var opener rune
	switch last {
	case ')':
		opener = '('
	case '）':
		opener = '（'
	case ']':
		opener = '['
	case '】':
		opener = '【'
	case '}':
		opener = '{'
	case '〕':
		opener = '〔'
	default:
		return text, "", false
	}
	depth := 0
	start := -1
	for i := len(runes) - 1; i >= 0; i-- {
		if runes[i] == last {
			depth++
		} else if runes[i] == opener {
			depth--
			if depth == 0 {
				start = i
				break
			}
		}
	}
	if start <= 0 {
		return text, "", false
	}
	return strings.TrimSpace(string(runes[:start])), string(runes[start+1 : len(runes)-1]), true
}

func stripOneTrailingBracketGroup(text string) (string, string, bool) {
	prefix, inner, ok := popTrailingBracketGroup(text)
	if !ok {
		return text, "", false
	}
	strip, versionLabel := classifyBracketGroup(strings.ToLower(inner))
	if !strip {
		return text, "", false
	}
	return prefix, versionLabel, true
}

var dashVersionSeparators = []string{" - ", " – ", " — ", " -", "～", "〜", "~"}

func stripOneVersionSuffix(text string) (string, string, bool) {
	for _, separator := range dashVersionSeparators {
		index := strings.LastIndex(text, separator)
		if index <= 0 {
			continue
		}
		inner := strings.Trim(strings.ToLower(text[index+len(separator):]), " -–—~～〜")
		if inner == "" || !containsAny(inner, titleVersionMarkers) {
			continue
		}
		candidate := strings.Trim(strings.TrimSpace(text[:index]), "-–—~～〜 ")
		if candidate != "" {
			return candidate, canonicalVersionLabel(inner), true
		}
	}
	return text, "", false
}

var featuredSuffixSeparators = []string{" featuring ", " feat. ", " feat.", " feat ", " ft. ", " ft.", " ft "}

func lastIndexFold(text, needle string) int {
	if needle == "" {
		return -1
	}
	for i := len(text) - len(needle); i >= 0; i-- {
		if strings.EqualFold(text[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func stripOneFeaturedSuffix(text string) (string, bool) {
	cut := -1
	for _, separator := range featuredSuffixSeparators {
		if index := lastIndexFold(text, separator); index > 0 && index > cut {
			cut = index
		}
	}
	if cut <= 0 {
		return text, false
	}
	candidate := strings.Trim(strings.TrimSpace(text[:cut]), "-–—~～〜 ")
	if candidate == "" {
		return text, false
	}
	return candidate, true
}

// parseTitle separates a work title from common trailing version markers.
// Version is only used to prefer the chart version; Raw/Base ignore punctuation
// and spacing.
func parseTitle(title string) titleParts {
	raw := compact(title)
	text := strings.TrimSpace(title)
	labels := make([]string, 0, 2)
	for {
		if next, label, ok := stripOneTrailingBracketGroup(text); ok {
			text = next
			if label != "" {
				labels = append(labels, label)
			}
			continue
		}
		if next, label, ok := stripOneVersionSuffix(text); ok {
			text = next
			if label != "" {
				labels = append(labels, label)
			}
			continue
		}
		if next, ok := stripOneFeaturedSuffix(text); ok {
			text = next
			continue
		}
		break
	}
	base := compact(text)
	if base == "" {
		base = raw
		labels = labels[:0]
	}
	coreText := text
	for {
		next, _, ok := popTrailingBracketGroup(coreText)
		if !ok || next == "" {
			break
		}
		coreText = next
	}
	core := compact(coreText)
	if core == "" {
		core = base
	}
	sort.Strings(labels)
	version := "original"
	unique := make([]string, 0, len(labels))
	for _, label := range labels {
		if label != "" && (len(unique) == 0 || unique[len(unique)-1] != label) {
			unique = append(unique, label)
		}
	}
	if len(unique) > 0 {
		version = strings.Join(unique, "|")
	}
	return titleParts{Raw: raw, Base: base, Version: version, Core: core, CoreText: strings.TrimSpace(coreText)}
}

func baseMatchScore(sourceBase, candidateBase string) int {
	if sourceBase == "" || candidateBase == "" {
		return 0
	}
	if sourceBase == candidateBase {
		return 100
	}
	if len([]rune(sourceBase)) < 4 || len([]rune(candidateBase)) < 4 {
		return 0
	}
	// Only treat a suffix as the same work when it is a CJK title embedded at
	// the end of a longer Latin/CJK bilingual title. Plain English suffixes such
	// as "Story" in "Love Story" are different works.
	shorter, longer := sourceBase, candidateBase
	if len([]rune(shorter)) > len([]rune(longer)) {
		shorter, longer = longer, shorter
	}
	if hasCJK(shorter) && hasASCIILetter(longer) && strings.HasSuffix(longer, shorter) {
		return 65
	}
	return 0
}

func hasCJK(value string) bool {
	for _, r := range value {
		if (r >= 0x3040 && r <= 0x30FF) || (r >= 0x3400 && r <= 0x9FFF) || (r >= 0xAC00 && r <= 0xD7AF) {
			return true
		}
	}
	return false
}

func hasASCIILetter(value string) bool {
	for _, r := range value {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			return true
		}
	}
	return false
}

func titleMatchScore(source, candidate titleParts) int {
	if source.Raw != "" && source.Raw == candidate.Raw {
		return 100
	}
	if source.Base != "" && source.Base == candidate.Base {
		return 80
	}
	if titleCoreMatch(source, candidate) {
		return 70
	}
	return baseMatchScore(source.Base, candidate.Base)
}

func titleCoreMatch(source, candidate titleParts) bool {
	return (source.Core != "" && source.Core == candidate.Base) ||
		(candidate.Core != "" && candidate.Core == source.Base)
}

func libraryArtistNames(song librarySong) []string {
	names := make([]string, 0, 2+len(song.Artists))
	names = append(names, song.Artist, song.DisplayArtist)
	for _, artist := range song.Artists {
		names = append(names, artist.Name)
	}
	return names
}

// songHasArtist reports an exact compact-name match against a track credit.
func songHasArtist(song librarySong, targetKey string) bool {
	if targetKey == "" {
		return false
	}
	for _, name := range libraryArtistNames(song) {
		if compact(name) == targetKey {
			return true
		}
	}
	return false
}

// artistCreditContains reports whether target appears as a whole credit inside
// name. It is a partial-match signal, not an exact identity.
func artistCreditContains(name, target string) bool {
	target = strings.TrimSpace(target)
	if len([]rune(target)) < 3 {
		return false
	}
	lowerName := normalizeText(name)
	lowerTarget := normalizeText(target)
	for offset := 0; offset < len(lowerName); {
		index := strings.Index(lowerName[offset:], lowerTarget)
		if index < 0 {
			return false
		}
		start := offset + index
		if hasCreditBoundaryBefore(lowerName, start) && hasCreditBoundaryAfter(lowerName, start+len(lowerTarget)) {
			return true
		}
		offset = start + 1
	}
	return false
}

func hasCreditBoundaryBefore(value string, index int) bool {
	if index == 0 {
		return true
	}
	before, _ := utf8.DecodeLastRuneInString(value[:index])
	return !unicode.IsLetter(before) && !unicode.IsDigit(before)
}

func hasCreditBoundaryAfter(value string, index int) bool {
	if index >= len(value) {
		return true
	}
	after, _ := utf8.DecodeRuneInString(value[index:])
	return !unicode.IsLetter(after) && !unicode.IsDigit(after)
}

// songMatchesEntryArtists accepts exact credits for the requested artist or
// any artist credited on the chart row, plus a boundary-checked substring
// fallback for combined credits such as "すなお from STAR☆ANIS".
func songMatchesEntryArtists(song librarySong, entryArtists []string) bool {
	for _, name := range entryArtists {
		if key := compact(name); key != "" && songHasArtist(song, key) {
			return true
		}
	}
	for _, target := range entryArtists {
		for _, name := range libraryArtistNames(song) {
			if artistCreditContains(name, target) {
				return true
			}
		}
	}
	return false
}

func isLosslessSuffix(suffix string) bool {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(suffix), ".")) {
	case "flac", "wav", "wave", "ape", "aiff", "aif", "alac", "wv", "wavpack", "dsf", "dff", "tak", "tta", "als":
		return true
	default:
		return false
	}
}

func qualityRank(song librarySong) int64 {
	if isLosslessSuffix(song.Suffix) || song.BitDepth > 0 {
		return int64(1)<<60 + int64(song.SamplingRate)*100000 + int64(song.BitDepth)
	}
	return int64(song.BitRate)
}

type scoredSong struct {
	song          librarySong
	score         int
	diff          int
	diffKnown     bool
	quality       int64
	versionMatch  bool
	strict        bool
	titlePartial  bool
	artistPartial bool
}

func candidateScore(entry topSongEntry, source, candidate titleParts, song librarySong) (scoredSong, bool) {
	score := titleMatchScore(source, candidate)
	if score == 0 {
		return scoredSong{}, false
	}
	diff := 0
	diffKnown := false
	if entry.DurationMs > 0 && song.Duration > 0 {
		diffKnown = true
		diff = song.Duration - (entry.DurationMs+500)/1000
		if diff < 0 {
			diff = -diff
		}
		switch {
		case diff <= 2:
			score += 20
		case diff <= 5:
			score += 14
		case diff <= 10:
			score += 7
		case diff <= 20:
			score += 1
		case diff > 30:
			score -= 20
		}
	}
	if score <= 0 {
		return scoredSong{}, false
	}
	return scoredSong{
		song:         song,
		score:        score,
		diff:         diff,
		diffKnown:    diffKnown,
		quality:      qualityRank(song),
		versionMatch: candidate.Version == source.Version,
	}, true
}

func betterMatch(a, b scoredSong) bool {
	if a.strict != b.strict {
		return a.strict
	}
	if a.versionMatch != b.versionMatch {
		return a.versionMatch
	}
	if a.score != b.score {
		return a.score > b.score
	}
	if a.diffKnown != b.diffKnown {
		return a.diffKnown
	}
	if a.diffKnown && a.diff != b.diff {
		return a.diff < b.diff
	}
	if a.quality != b.quality {
		return a.quality > b.quality
	}
	return a.song.ID < b.song.ID
}

func titleMatchesStrict(source, candidate titleParts) bool {
	return source.Base != "" && source.Base == candidate.Base && source.Version == candidate.Version
}

func rankCandidates(entry topSongEntry, source titleParts, candidates []librarySong, targetKey string) []scoredSong {
	ranked := make([]scoredSong, 0, len(candidates))
	for _, candidate := range candidates {
		parts := parseTitle(candidate.Title)
		scored, ok := candidateScore(entry, source, parts, candidate)
		if ok {
			scored.titlePartial = !titleMatchesStrict(source, parts)
			scored.artistPartial = !songHasArtist(candidate, targetKey)
			scored.strict = !scored.titlePartial && !scored.artistPartial
			ranked = append(ranked, scored)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		return betterMatch(ranked[i], ranked[j])
	})
	return ranked
}

// matchTopSongsToLibrary matches chart rows to library songs. scope="best"
// returns one best song per chart row; scope="all" adds every matching version
// and copy of the same work after those best matches. Strict matches require
// an exact normalized title/version and the requested artist; other eligible
// matches are recorded as partial. A positive limit caps the number of
// returned songs. Versions of the same work are adjacent in first-chart-entry
// order.
func matchTopSongsToLibrary(entries []topSongEntry, candidates []librarySong, artistName, scope string, limit int, includePartial bool) topSongMatch {
	entryParts := make([]titleParts, len(entries))
	workOrder := make([]string, 0)
	works := make(map[string]bool)
	for index, entry := range entries {
		parts := parseTitle(entry.Title)
		entryParts[index] = parts
		if parts.Base != "" && !works[parts.Base] {
			works[parts.Base] = true
			workOrder = append(workOrder, parts.Base)
		}
	}

	targetKey := compact(artistName)
	seenCandidate := make(map[string]bool)
	candidatesByWork := make(map[string][]librarySong)
	for _, candidate := range candidates {
		if candidate.ID == "" || seenCandidate[candidate.ID] {
			continue
		}
		parts := parseTitle(candidate.Title)
		if parts.Base == "" {
			continue
		}
		workKey := ""
		if works[parts.Base] {
			workKey = parts.Base
		} else {
			longest := -1
			for index := range entries {
				source := entryParts[index]
				matches := baseMatchScore(source.Base, parts.Base) > 0 || titleCoreMatch(source, parts)
				if matches && len([]rune(source.Base)) > longest {
					workKey = source.Base
					longest = len([]rune(source.Base))
				}
			}
		}
		if workKey == "" {
			continue
		}
		seenCandidate[candidate.ID] = true
		candidatesByWork[workKey] = append(candidatesByWork[workKey], candidate)
	}

	entryArtistNames := make([][]string, len(entries))
	for index, entry := range entries {
		names := make([]string, 0, len(entry.Artists)+1)
		names = append(names, entry.Artists...)
		if artistName != "" {
			names = append(names, artistName)
		}
		entryArtistNames[index] = names
	}

	rankedByEntry := make([][]scoredSong, len(entries))
	for index := range entries {
		workKey := entryParts[index].Base
		if workKey == "" {
			continue
		}
		pool := candidatesByWork[workKey]
		eligible := make([]librarySong, 0, len(pool))
		for _, candidate := range pool {
			if songMatchesEntryArtists(candidate, entryArtistNames[index]) {
				eligible = append(eligible, candidate)
			}
		}
		rankedByEntry[index] = rankCandidates(entries[index], entryParts[index], eligible, targetKey)
	}

	match := topSongMatch{Songs: make([]librarySong, 0, len(candidates))}
	for index := range entries {
		ranked := rankedByEntry[index]
		if len(ranked) == 0 {
			match.Missing = append(match.Missing, entries[index])
			match.Unmatched = append(match.Unmatched, entries[index])
			continue
		}
		hasStrict := false
		for _, candidate := range ranked {
			if candidate.strict {
				hasStrict = true
				break
			}
		}
		if !hasStrict {
			match.Unmatched = append(match.Unmatched, entries[index])
			if !includePartial {
				best := ranked[0]
				match.Partial = append(match.Partial, partialTopSong{
					Entry:         entries[index],
					Song:          best.song,
					TitlePartial:  best.titlePartial,
					ArtistPartial: best.artistPartial,
				})
			}
		}
	}

	used := make(map[string]bool)
	selectedByWork := make(map[string][]librarySong)
	remaining := limit
	if remaining <= 0 {
		remaining = len(candidates)
	}
	// Reserve one match per chart row first. Extra versions and copies must not
	// use up the slots that belong to other rows when the result is capped.
	for index := range entries {
		if remaining == 0 {
			break
		}
		for _, candidate := range rankedByEntry[index] {
			if used[candidate.song.ID] || (!includePartial && !candidate.strict) {
				continue
			}
			used[candidate.song.ID] = true
			workKey := entryParts[index].Base
			selectedByWork[workKey] = append(selectedByWork[workKey], candidate.song)
			remaining--
			if includePartial && !candidate.strict {
				match.Partial = append(match.Partial, partialTopSong{
					Entry:         entries[index],
					Song:          candidate.song,
					TitlePartial:  candidate.titlePartial,
					ArtistPartial: candidate.artistPartial,
				})
			}
			break
		}
	}
	if scope == "all" {
		for index := range entries {
			if remaining == 0 {
				break
			}
			for _, candidate := range rankedByEntry[index] {
				if used[candidate.song.ID] || (!includePartial && !candidate.strict) {
					continue
				}
				used[candidate.song.ID] = true
				workKey := entryParts[index].Base
				selectedByWork[workKey] = append(selectedByWork[workKey], candidate.song)
				remaining--
				if remaining == 0 {
					break
				}
			}
		}
	}
	for _, workKey := range workOrder {
		match.Songs = append(match.Songs, selectedByWork[workKey]...)
	}
	sort.SliceStable(match.Partial, func(i, j int) bool {
		return match.Partial[i].Entry.Rank < match.Partial[j].Entry.Rank
	})
	return match
}
