package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"unicode"
)

//go:embed dicts/*.gz
var dictFS embed.FS

const (
	enAlphaSize = 27 // 'a'..'z' (0..25) + boundary (26)
	ruAlphaSize = 34 // 'а'..'я' (0..31), 'ё' (32) + boundary (33)
)

type wordEntry struct {
	hash uint64
	rank uint32 // 1-based frequency rank (smaller = more frequent)
}

type ngramModel struct {
	size    int
	counts  []uint32
	logProb []float32
}

type Detector struct {
	mu         sync.RWMutex
	enWords    []wordEntry
	ruWords    []wordEntry
	enPrefixes []uint64
	ruPrefixes []uint64
	enBigrams  ngramModel
	ruBigrams  ngramModel
	userEN     map[string]bool
	userRU     map[string]bool
}

func getUserDictPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "user_dict.txt"
	}
	return filepath.Join(filepath.Dir(exe), "user_dict.txt")
}

func ensureDefaultUserDict(path string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	const template = "# Пользовательский словарь GoSwitch (по одному слову на строку)\n" +
		"# Строки, начинающиеся с # или //, игнорируются.\n" +
		"# Слова на латинице защищаются от переключения на русский, а на кириллице — от переключения на английский.\n" +
		"# Примеры:\n" +
		"# kubernetes\n" +
		"# докер\n"
	_ = os.WriteFile(path, []byte(template), 0644)
}

func NewDetector() (*Detector, error) {
	enWords, enPrefixes, enBigrams, err := loadGzDict("dicts/en.txt.gz", LangEN)
	if err != nil {
		return nil, err
	}
	ruWords, ruPrefixes, ruBigrams, err := loadGzDict("dicts/ru.txt.gz", LangRU)
	if err != nil {
		return nil, err
	}
	runtime.GC()
	debug.FreeOSMemory()
	return &Detector{
		enWords:    enWords,
		ruWords:    ruWords,
		enPrefixes: enPrefixes,
		ruPrefixes: ruPrefixes,
		enBigrams:  enBigrams,
		ruBigrams:  ruBigrams,
		userEN:     make(map[string]bool),
		userRU:     make(map[string]bool),
	}, nil
}

func (d *Detector) IsUserWord(lang Lang, word string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if lang == LangEN {
		return d.userEN[word]
	}
	return d.userRU[word]
}

func (d *Detector) LoadUserDict(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	return d.LoadUserDictFromReader(f)
}

func (d *Detector) ReloadUserDict(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			d.mu.Lock()
			d.userEN = make(map[string]bool)
			d.userRU = make(map[string]bool)
			d.mu.Unlock()
			return nil
		}
		return err
	}
	defer f.Close()

	d.mu.Lock()
	d.userEN = make(map[string]bool)
	d.userRU = make(map[string]bool)
	d.mu.Unlock()
	return d.LoadUserDictFromReader(f)
}

func (d *Detector) LoadUserDictFromReader(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	addedEN := false
	addedRU := false
	d.mu.Lock()
	defer d.mu.Unlock()
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		w := strings.ToLower(line)
		hasCyr := false
		hasLat := false
		for _, ch := range w {
			if unicode.Is(unicode.Cyrillic, ch) {
				hasCyr = true
			} else if ch >= 'a' && ch <= 'z' {
				hasLat = true
			}
		}
		if hasCyr {
			if !d.userRU[w] {
				d.userRU[w] = true
				d.ruWords = append(d.ruWords, wordEntry{hash: fnv1a64(w), rank: 1})
				d.ruPrefixes = appendWordPrefixes(d.ruPrefixes, w)
				addedRU = true
			}
		} else if hasLat {
			if !d.userEN[w] {
				d.userEN[w] = true
				d.enWords = append(d.enWords, wordEntry{hash: fnv1a64(w), rank: 1})
				d.enPrefixes = appendWordPrefixes(d.enPrefixes, w)
				addedEN = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if addedEN {
		sortWordEntries(d.enWords)
		d.enPrefixes = sortUniqueUint64(d.enPrefixes)
	}
	if addedRU {
		sortWordEntries(d.ruWords)
		d.ruPrefixes = sortUniqueUint64(d.ruPrefixes)
	}
	return nil
}

func fnv1a64(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}

func charIndex(r rune, lang Lang) int {
	if lang == LangEN {
		if r >= 'a' && r <= 'z' {
			return int(r - 'a')
		}
		return -1
	}
	if r >= 'а' && r <= 'я' {
		return int(r - 'а')
	}
	if r == 'ё' {
		return 32
	}
	return -1
}

func appendWordPrefixes(dst []uint64, w string) []uint64 {
	runes := []rune(w)
	maxLen := len(runes)
	if maxLen > 6 {
		maxLen = 6
	}
	for l := 3; l <= maxLen; l++ {
		dst = append(dst, fnv1a64(string(runes[:l])))
	}
	return dst
}

func sortWordEntries(entries []wordEntry) {
	slices.SortFunc(entries, func(a, b wordEntry) int {
		if a.hash < b.hash {
			return -1
		}
		if a.hash > b.hash {
			return 1
		}
		if a.rank < b.rank {
			return -1
		}
		if a.rank > b.rank {
			return 1
		}
		return 0
	})
}

func sortUniqueUint64(vals []uint64) []uint64 {
	slices.Sort(vals)
	return slices.Compact(vals)
}

func buildNgramModel(size int, counts []uint32) ngramModel {
	logProb := make([]float32, size*size)
	const alpha = 0.25
	for a := 0; a < size; a++ {
		var rowTotal float64
		base := a * size
		for b := 0; b < size; b++ {
			rowTotal += float64(counts[base+b])
		}
		denom := rowTotal + alpha*float64(size)
		for b := 0; b < size; b++ {
			p := (float64(counts[base+b]) + alpha) / denom
			logProb[base+b] = float32(math.Log(p))
		}
	}
	return ngramModel{
		size:    size,
		counts:  counts,
		logProb: logProb,
	}
}

func loadGzDict(path string, lang Lang) ([]wordEntry, []uint64, ngramModel, error) {
	data, err := dictFS.ReadFile(path)
	if err != nil {
		return nil, nil, ngramModel{}, err
	}
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, nil, ngramModel{}, err
	}
	defer gr.Close()

	alphaSize := enAlphaSize
	if lang == LangRU {
		alphaSize = ruAlphaSize
	}
	boundary := alphaSize - 1
	counts := make([]uint32, alphaSize*alphaSize)

	entries := make([]wordEntry, 0, 50500)
	prefixes := make([]uint64, 0, 120000)

	scanner := bufio.NewScanner(gr)
	var rank uint32
	for scanner.Scan() {
		w := strings.ToLower(strings.TrimSpace(scanner.Text()))
		if w == "" {
			continue
		}
		rank++
		entries = append(entries, wordEntry{hash: fnv1a64(w), rank: rank})
		prefixes = appendWordPrefixes(prefixes, w)

		// Train character bigram model on clean alphabetic words
		weight := uint32(1)
		if rank <= 2000 {
			weight = 8
		} else if rank <= 10000 {
			weight = 4
		} else if rank <= 25000 {
			weight = 2
		}

		prev := boundary
		validAlpha := true
		var idxs [64]int
		n := 0
		for _, r := range w {
			idx := charIndex(r, lang)
			if idx < 0 {
				validAlpha = false
				break
			}
			if n < len(idxs) {
				idxs[n] = idx
				n++
			}
		}
		if validAlpha && n >= 2 {
			for i := 0; i < n; i++ {
				cur := idxs[i]
				counts[prev*alphaSize+cur] += weight
				prev = cur
			}
			counts[prev*alphaSize+boundary] += weight
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, ngramModel{}, err
	}

	sortWordEntries(entries)
	prefixes = sortUniqueUint64(prefixes)
	model := buildNgramModel(alphaSize, counts)
	return entries, prefixes, model, nil
}

func wordRank(entries []wordEntry, word string) (uint32, bool) {
	h := fnv1a64(word)
	idx, found := slices.BinarySearchFunc(entries, h, func(e wordEntry, target uint64) int {
		if e.hash < target {
			return -1
		}
		if e.hash > target {
			return 1
		}
		return 0
	})
	if !found {
		return 0, false
	}
	return entries[idx].rank, true
}

func (d *Detector) hasWord(lang Lang, word string) bool {
	if lang == LangEN {
		_, ok := wordRank(d.enWords, word)
		return ok
	}
	_, ok := wordRank(d.ruWords, word)
	return ok
}

func (d *Detector) wordRank(lang Lang, word string) (uint32, bool) {
	if lang == LangEN {
		return wordRank(d.enWords, word)
	}
	return wordRank(d.ruWords, word)
}

func (d *Detector) hasPrefix(lang Lang, prefix string) bool {
	runes := []rune(prefix)
	if len(runes) > 6 {
		prefix = string(runes[:6])
	}
	h := fnv1a64(prefix)
	if lang == LangEN {
		_, found := slices.BinarySearch(d.enPrefixes, h)
		return found
	}
	_, found := slices.BinarySearch(d.ruPrefixes, h)
	return found
}

// scoreWord computes average bigram log-probability and number of unseen bigrams.
// Returns ok=false if the word contains non-alphabetic characters for that language.
func (d *Detector) scoreWord(word string, lang Lang, includeEnd bool) (avgLogProb float64, unseen int, ok bool) {
	model := &d.enBigrams
	if lang == LangRU {
		model = &d.ruBigrams
	}
	size := model.size
	boundary := size - 1

	prev := boundary
	var sum float64
	var steps int
	for _, r := range word {
		idx := charIndex(r, lang)
		if idx < 0 {
			return 0, 0, false
		}
		pos := prev*size + idx
		sum += float64(model.logProb[pos])
		if model.counts[pos] == 0 {
			unseen++
		}
		steps++
		prev = idx
	}
	if steps < 2 {
		return 0, 0, false
	}
	if includeEnd {
		pos := prev*size + boundary
		sum += float64(model.logProb[pos])
		if model.counts[pos] == 0 {
			unseen++
		}
		steps++
	}
	return sum / float64(steps), unseen, true
}

// Short 2-letter abbreviations / tech terms that should never be auto-switched from EN to RU
var safeShortEN = map[string]bool{
	"cd": true, "ls": true, "rm": true, "cp": true, "mv": true,
	"id": true, "ip": true, "ui": true, "ux": true, "db": true,
	"os": true, "pc": true, "tv": true, "hr": true, "pr": true,
	"qa": true, "pm": true, "js": true, "ts": true, "go": true,
	"py": true, "rb": true, "rs": true, "sh": true, "ok": true,
	"hi": true, "io": true, "ai": true, "ml": true, "ci": true,
	"vs": true, "mr": true, "ms": true, "dr": true, "me": true,
	"my": true, "no": true, "so": true, "to": true, "do": true,
	"in": true, "is": true, "it": true, "if": true, "of": true,
	"on": true, "or": true, "up": true, "we": true, "he": true,
	"by": true, "as": true, "at": true, "an": true, "am": true,
	"be": true, "us": true, "oh": true, "ah": true, "ha": true,
}

// Common 2-letter Russian words when typed in EN layout
var forceSwitch2ENtoRU = map[string]bool{
	"yt": true,  // не
	"lf": true,  // да
	"yf": true,  // на
	"jy": true,  // он
	"gj": true,  // по
	"ns": true,  // ты
	"vs": false, // конфликт с vs (versus) - не трогаем
	"ds": true,  // вы
	"nj": true,  // то
	"pf": true,  // за
	"yj": true,  // но
	"bp": true,  // из
	"jn": true,  // от
	"lj": true,  // до
	"dj": true,  // во
	"cj": true,  // со
	"ye": true,  // ну
	"kb": true,  // ли
	",s": true,  // бы
	";t": true,  // же
	"ne": true,  // ту
	"jr": true,  // ок
}

// Common 2-letter English words when typed in RU layout
var forceSwitch2RUtoEN = map[string]bool{
	"рш": true,  // hi
	"тщ": true,  // no
	"пщ": true,  // go
	"вщ": true,  // do
	"ша": true,  // if
	"шт": false, // конфликт с "шт" (штук) - не трогаем
	"шы": true,  // is
	"ше": true,  // it
	"ещ": true,  // to
	"ща": false, // конфликт с "ща" (сейчас) - не трогаем
	"щт": true,  // on
	"щк": true,  // or
	"гз": true,  // up
	"ьн": true,  // my
	"ьу": true,  // me
	"цу": true,  // we
	"ру": true,  // he
	"ин": true,  // by
	"фы": true,  // as
	"фе": true,  // at
	"щл": true,  // ok
}

// isCodeOrLiteralToken returns true if keys represent numbers, URLs, paths, emails,
// snake_case, CamelCase, or technical identifiers that should never be auto-switched.
func isCodeOrLiteralToken(keys []KeyPress, curStr string, curLang Lang) bool {
	// Any unshifted digit (0-9) -> version, number, ID, hex, etc.
	for _, k := range keys {
		if k.VK >= 0x30 && k.VK <= 0x39 && !k.Shift {
			return true
		}
	}

	// Code/path/URL/email characters
	for _, r := range curStr {
		switch r {
		case '_', '=', '+', '*', '\\', '|', '<', '>', '{', '}', '@', '#', '$', '%', '^', '&', '~':
			return true
		}
	}
	if curLang == LangEN && strings.ContainsRune(curStr, '/') {
		return true
	}

	// CamelCase (e.g. myFunc, GoSwitch, iPhone, getID) - internal uppercase letter after lowercase,
	// excluding CapsLock inversion (1st char lower, all remaining chars upper like "пРИВЕТ" / "hELLO").
	runes := []rune(curStr)
	hasLower := false
	isCapsInverted := len(runes) >= 3 && unicode.IsLower(runes[0])
	if isCapsInverted {
		for i := 1; i < len(runes); i++ {
			if !unicode.IsUpper(runes[i]) {
				isCapsInverted = false
				break
			}
		}
	}
	if !isCapsInverted {
		for i, r := range runes {
			if unicode.IsLower(r) {
				hasLower = true
			} else if unicode.IsUpper(r) && i > 0 && hasLower {
				return true
			}
		}
	}

	return false
}

// isOuterPunctKey returns true if this key is outer punctuation in curLang
// (never a letter in curLang).
func isOuterPunctKey(k KeyPress, curLang Lang) bool {
	r := k.EN
	if curLang == LangRU {
		r = k.RU
	}
	switch r {
	case '(', ')', '"', '!', '?', ':', ';', '-', '/', '№':
		return true
	case '.', ',':
		// In RU, '.' and ',' are VK_OEM_2 (0xBF), not letters.
		// In EN, '.' and ',' are VK_OEM_PERIOD/COMMA (letters ю/б in RU) — handled carefully below.
		return curLang == LangRU
	}
	return false
}

// trimOuterPunct strips leading/trailing non-letter punctuation keys in curLang.
func trimOuterPunct(keys []KeyPress, curLang Lang) []KeyPress {
	start := 0
	end := len(keys)
	for start < end && isOuterPunctKey(keys[start], curLang) {
		start++
	}
	for end > start && isOuterPunctKey(keys[end-1], curLang) {
		end--
	}
	return keys[start:end]
}

// isTrailingENPunct returns true if the key produces sentence punctuation at the end of an EN word
// (like '.', ',', ';', ':', '\'', '"', ')', '!', '?').
func isTrailingENPunct(k KeyPress) bool {
	switch k.EN {
	case '.', ',', ';', ':', '\'', '"', ')', '!', '?', ']':
		return true
	}
	return false
}

// isDotIdentifierEN checks if s looks like "foo.bar", "file.go", "index.html", "obj.id".
func (d *Detector) isDotIdentifierEN(s string) bool {
	if !strings.ContainsRune(s, '.') {
		return false
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return false
	}
	validParts := 0
	for _, p := range parts {
		if p == "" {
			continue
		}
		// Must be pure ASCII letters
		for _, r := range p {
			if r < 'a' || r > 'z' {
				return false
			}
		}
		if d.hasWord(LangEN, p) || safeShortEN[p] || d.userEN[p] || len(p) <= 4 {
			validParts++
		}
	}
	return validParts == len(parts)
}

// isSlashDate returns true if s is a valid DD/MM/YYYY or DD/MM/YY date (e.g. "24/12/2026", "01/05/26").
func isSlashDate(s string) bool {
	return isDelimitedDate(s, '/')
}

// isDotDate returns true if s is a valid DD.MM.YYYY or DD.MM.YY date (e.g. "24.12.2026").
func isDotDate(s string) bool {
	return isDelimitedDate(s, '.')
}

func isDelimitedDate(s string, sep byte) bool {
	parts := strings.Split(s, string(sep))
	if len(parts) != 3 {
		return false
	}
	day, ok1 := parseSmallDigits(parts[0], 1, 2)
	month, ok2 := parseSmallDigits(parts[1], 1, 2)
	if !ok1 || !ok2 || day < 1 || day > 31 || month < 1 || month > 12 {
		return false
	}
	if len(parts[2]) == 2 {
		_, ok3 := parseSmallDigits(parts[2], 2, 2)
		return ok3
	}
	if len(parts[2]) == 4 {
		year, ok3 := parseSmallDigits(parts[2], 4, 4)
		return ok3 && year >= 1900 && year <= 2199
	}
	return false
}

func parseSmallDigits(s string, minLen, maxLen int) (int, bool) {
	if len(s) < minLen || len(s) > maxLen {
		return 0, false
	}
	val := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		val = val*10 + int(s[i]-'0')
	}
	return val, true
}

func (d *Detector) ShouldSwitch(keys []KeyPress, curLang Lang) (Lang, bool) {
	if len(keys) < 2 {
		return curLang, false
	}

	rawCurStr := wordToString(keys, curLang)

	// Date typed with '/' in EN layout (where '/' is the RU '.' key): 24/12/2026 -> 24.12.2026
	if curLang == LangEN {
		coreDate := trimOuterPunct(keys, LangEN)
		if len(coreDate) >= 6 && isSlashDate(wordToString(coreDate, LangEN)) {
			return LangRU, true
		}
	}

	if isCodeOrLiteralToken(keys, rawCurStr, curLang) {
		return curLang, false
	}

	coreKeys := trimOuterPunct(keys, curLang)
	if len(coreKeys) < 2 {
		return curLang, false
	}

	altLang := LangRU
	if curLang == LangRU {
		altLang = LangEN
	}

	curStr := wordToString(coreKeys, curLang)
	altStr := wordToString(coreKeys, altLang)
	curLower := strings.ToLower(curStr)
	altLower := strings.ToLower(altStr)

	// 2-letter handling
	if len(coreKeys) == 2 {
		if curLang == LangEN {
			if d.userEN[curLower] || safeShortEN[curLower] {
				return curLang, false
			}
			if d.userRU[altLower] || forceSwitch2ENtoRU[curLower] {
				return LangRU, true
			}
		} else if curLang == LangRU {
			if d.userRU[curLower] {
				return curLang, false
			}
			if d.userEN[altLower] || forceSwitch2RUtoEN[curLower] {
				return LangEN, true
			}
		}
		return curLang, false
	}

	// Skip ALL-CAPS abbreviations unless they contain RU-only OEM keys in EN mode
	if isAllUpper(curStr) && !hasNonLetterOEM(coreKeys, curLang) {
		return curLang, false
	}

	// 1. Exact dictionary check (full core word)
	if curLang == LangEN {
		if d.userEN[curLower] || d.hasWord(LangEN, curLower) {
			return curLang, false
		}
		if d.userRU[altLower] || d.hasWord(LangRU, altLower) {
			return LangRU, true
		}
		// Check if EN word has trailing punctuation (e.g. "hello.", "test,", "foo;")
		trimmedEN := coreKeys
		for len(trimmedEN) > 0 && isTrailingENPunct(trimmedEN[len(trimmedEN)-1]) {
			trimmedEN = trimmedEN[:len(trimmedEN)-1]
		}
		if len(trimmedEN) >= 2 && len(trimmedEN) < len(coreKeys) {
			enBase := strings.ToLower(wordToString(trimmedEN, LangEN))
			if d.userEN[enBase] || d.hasWord(LangEN, enBase) || safeShortEN[enBase] || isLikelyEnglishContraction(enBase) {
				return curLang, false
			}
		}
		// Protect dot-separated identifiers like "file.go", "index.html", "obj.id"
		if d.isDotIdentifierEN(curLower) {
			return curLang, false
		}
		// Protect valid English contractions like "don't", "we're"
		if isLikelyEnglishContraction(curLower) {
			return curLang, false
		}
	} else {
		if d.userRU[curLower] || d.hasWord(LangRU, curLower) {
			return curLang, false
		}
		if d.userEN[altLower] || d.hasWord(LangEN, altLower) {
			return LangEN, true
		}
	}

	// 2. Dictionary-trained bigram language model & strong structural heuristics
	if curLang == LangEN {
		// Words with RU-only OEM keys (х, ъ, ж, э, б, ю, ё) that aren't trailing EN punctuation or contractions
		if hasNonLetterOEM(coreKeys, LangEN) {
			altScore, altUnseen, altOK := d.scoreWord(altLower, LangRU, true)
			if altOK && hasRuVowel(altLower) && altUnseen == 0 && altScore > -4.6 {
				return LangRU, true
			}
			// Allow 1 unseen bigram for longer inflected/slang RU words with OEM letters
			if altOK && len([]rune(altLower)) >= 5 && hasRuVowel(altLower) && altUnseen <= 1 && altScore > -4.2 {
				return LangRU, true
			}
		}

		// Compare EN vs RU bigram models for pure-letter words (handles inflected Russian words with y/e/u/i/o/a!)
		curScore, curUnseen, curOK := d.scoreWord(curLower, LangEN, true)
		altScore, altUnseen, altOK := d.scoreWord(altLower, LangRU, true)
		if curOK && altOK && hasRuVowel(altLower) {
			// If EN has no vowels in a >=4-letter word and RU is valid -> switch
			if len([]rune(curLower)) >= 4 && !hasEnVowel(curLower) && altUnseen <= 1 && altScore > -4.8 {
				return LangRU, true
			}
			// If EN has impossible (unseen) bigrams while RU has all valid bigrams and higher score
			if curUnseen >= 1 && altUnseen == 0 && altScore > curScore+0.6 {
				return LangRU, true
			}
			// Strong statistical margin even if EN bigrams technically exist in rare loanwords
			if len([]rune(curLower)) >= 4 && altUnseen == 0 && altScore-curScore > 1.35 && altScore > -4.2 {
				return LangRU, true
			}
		}
	} else {
		runes := []rune(curLower)
		// RU word starting with ъ, ь, ы is almost certainly EN
		if len(runes) >= 3 && (runes[0] == 'ъ' || runes[0] == 'ь' || runes[0] == 'ы') && hasEnVowel(altLower) {
			if _, altUnseen, altOK := d.scoreWord(altLower, LangEN, true); altOK && altUnseen <= 1 {
				return LangEN, true
			}
		}

		curScore, curUnseen, curOK := d.scoreWord(curLower, LangRU, true)
		altScore, altUnseen, altOK := d.scoreWord(altLower, LangEN, true)
		if curOK && altOK && hasEnVowel(altLower) {
			// No RU vowels in >=4 letter word (3-letter Russian consonant clusters exist like "взг" or abbrevs)
			if len(runes) >= 4 && !hasRuVowel(curLower) && altUnseen == 0 && altScore > -4.6 {
				return LangEN, true
			}
			// Impossible RU bigrams while EN is clean and much better
			if curUnseen >= 1 && altUnseen == 0 && altScore > curScore+0.6 {
				return LangEN, true
			}
			// Strong statistical margin
			if len(runes) >= 4 && altUnseen == 0 && altScore-curScore > 1.35 && altScore > -4.2 {
				return LangEN, true
			}
		}
	}

	return curLang, false
}

// ShouldSwitchLive performs high-confidence mid-word layout detection while typing
// (without waiting for Space/Enter/Tab). It strictly checks that the current buffer
// is NOT a valid prefix in the current language AND IS a valid prefix in the target language,
// eliminating false mid-word switches on valid words like "взгляд", "план", "foo.", "kubernetes".
func (d *Detector) ShouldSwitchLive(keys []KeyPress, curLang Lang) (Lang, bool) {
	if len(keys) < 4 {
		return curLang, false
	}

	curStr := wordToString(keys, curLang)
	if isCodeOrLiteralToken(keys, curStr, curLang) {
		return curLang, false
	}
	if isAllUpper(curStr) && !hasNonLetterOEM(keys, curLang) {
		return curLang, false
	}

	altLang := LangRU
	if curLang == LangRU {
		altLang = LangEN
	}
	curLower := strings.ToLower(curStr)
	altLower := strings.ToLower(wordToString(keys, altLang))

	if curLang == LangEN {
		// Never live-switch if current string is a known word, user word, or valid EN prefix
		if d.userEN[curLower] || d.hasWord(LangEN, curLower) || d.hasPrefix(LangEN, curLower) {
			return curLang, false
		}
		// Never live-switch on contractions or trailing punctuation after a valid EN word/prefix (e.g. "foo.", "test,", "don'")
		if strings.HasSuffix(curLower, "'") || isLikelyEnglishContraction(curLower) {
			return curLang, false
		}
		if isTrailingENPunct(keys[len(keys)-1]) {
			prevLower := strings.ToLower(wordToString(keys[:len(keys)-1], LangEN))
			if d.userEN[prevLower] || d.hasWord(LangEN, prevLower) || d.hasPrefix(LangEN, prevLower) || safeShortEN[prevLower] {
				return curLang, false
			}
		}
		if d.isDotIdentifierEN(curLower) {
			return curLang, false
		}

		// Target must be a real RU prefix (or full RU word)
		if !d.hasPrefix(LangRU, altLower) && !d.hasWord(LangRU, altLower) && !d.userRU[altLower] {
			return curLang, false
		}

		// Require strong evidence that curLower cannot be EN
		if hasNonLetterOEM(keys, LangEN) && hasRuVowel(altLower) {
			return LangRU, true
		}
		curScore, curUnseen, curOK := d.scoreWord(curLower, LangEN, false)
		altScore, altUnseen, altOK := d.scoreWord(altLower, LangRU, false)
		if curOK && altOK && altUnseen == 0 {
			if !hasEnVowel(curLower) && hasRuVowel(altLower) {
				return LangRU, true
			}
			if curUnseen >= 1 && altScore > curScore+0.8 {
				return LangRU, true
			}
			if len([]rune(curLower)) >= 4 && altScore-curScore > 0.9 && altScore > -4.0 {
				return LangRU, true
			}
		}
	} else if curLang == LangRU {
		// Never live-switch if current string is a known word, user word, or valid RU prefix (e.g. "взгл", "план", "мгно")
		if d.userRU[curLower] || d.hasWord(LangRU, curLower) || d.hasPrefix(LangRU, curLower) {
			return curLang, false
		}
		// Target must be a real EN prefix (or full EN word)
		if !d.hasPrefix(LangEN, altLower) && !d.hasWord(LangEN, altLower) && !d.userEN[altLower] {
			return curLang, false
		}

		runes := []rune(curLower)
		if (runes[0] == 'ъ' || runes[0] == 'ь' || runes[0] == 'ы') && hasEnVowel(altLower) {
			return LangEN, true
		}
		curScore, curUnseen, curOK := d.scoreWord(curLower, LangRU, false)
		altScore, altUnseen, altOK := d.scoreWord(altLower, LangEN, false)
		if curOK && altOK && altUnseen == 0 {
			if !hasRuVowel(curLower) && hasEnVowel(altLower) {
				return LangEN, true
			}
			if curUnseen >= 1 && altScore > curScore+0.8 {
				return LangEN, true
			}
			if len(runes) >= 4 && altScore-curScore > 0.9 && altScore > -4.0 {
				return LangEN, true
			}
		}
	}

	return curLang, false
}

func isAllUpper(s string) bool {
	hasUpper := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if !unicode.IsUpper(r) {
				return false
			}
			hasUpper = true
		}
	}
	return hasUpper
}

func hasNonLetterOEM(keys []KeyPress, lang Lang) bool {
	for _, k := range keys {
		if lang == LangEN {
			switch k.VK {
			case 0xBA, 0xBC, 0xBE, 0xC0, 0xDB, 0xDD, 0xDE:
				return true
			}
		}
	}
	return false
}

func isLikelyEnglishContraction(s string) bool {
	if !strings.ContainsRune(s, '\'') {
		return false
	}
	suffixes := []string{"'t", "'s", "'m", "'re", "'ll", "'ve", "'d"}
	for _, suf := range suffixes {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

func hasEnVowel(s string) bool {
	for _, r := range s {
		switch r {
		case 'a', 'e', 'i', 'o', 'u', 'y':
			return true
		}
	}
	return false
}

func hasRuVowel(s string) bool {
	for _, r := range s {
		switch r {
		case 'а', 'е', 'ё', 'и', 'о', 'у', 'ы', 'э', 'ю', 'я':
			return true
		}
	}
	return false
}
