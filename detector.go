package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"unicode"
)

//go:embed dicts/*.gz
var dictFS embed.FS

type Detector struct {
	enHashes []uint64
	ruHashes []uint64
	userEN   map[string]bool
	userRU   map[string]bool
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
	en, err := loadGzDict("dicts/en.txt.gz")
	if err != nil {
		return nil, err
	}
	ru, err := loadGzDict("dicts/ru.txt.gz")
	if err != nil {
		return nil, err
	}
	runtime.GC()
	debug.FreeOSMemory()
	return &Detector{
		enHashes: en,
		ruHashes: ru,
		userEN:   make(map[string]bool),
		userRU:   make(map[string]bool),
	}, nil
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

func (d *Detector) LoadUserDictFromReader(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	addedEN := false
	addedRU := false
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
			} else if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
				hasLat = true
			}
		}
		if hasCyr {
			if !d.userRU[w] {
				d.userRU[w] = true
				d.ruHashes = append(d.ruHashes, fnv1a64(w))
				addedRU = true
			}
		} else if hasLat {
			if !d.userEN[w] {
				d.userEN[w] = true
				d.enHashes = append(d.enHashes, fnv1a64(w))
				addedEN = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if addedEN {
		slices.Sort(d.enHashes)
	}
	if addedRU {
		slices.Sort(d.ruHashes)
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

func loadGzDict(path string) ([]uint64, error) {
	data, err := dictFS.ReadFile(path)
	if err != nil {
		return nil, err
	}
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gr.Close()

	hashes := make([]uint64, 0, 50500)
	scanner := bufio.NewScanner(gr)
	for scanner.Scan() {
		w := strings.TrimSpace(scanner.Text())
		if w != "" {
			hashes = append(hashes, fnv1a64(w))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	slices.Sort(hashes)
	return hashes, nil
}

func hasWord(hashes []uint64, word string) bool {
	_, found := slices.BinarySearch(hashes, fnv1a64(word))
	return found
}

// Short 2-letter abbreviations / tech terms that should never be auto-switched from EN to RU
var safeShortEN = map[string]bool{
	"cd": true, "ls": true, "rm": true, "cp": true, "mv": true,
	"id": true, "ip": true, "ui": true, "ux": true, "db": true,
	"os": true, "pc": true, "tv": true, "hr": true, "pr": true,
	"qa": true, "pm": true, "js": true, "ts": true, "go": true,
	"py": true, "rb": true, "rs": true, "sh": true, "ok": true,
	"hi": true, "io": true, "ai": true, "ml": true, "ci": true,
	"vs": true, "mr": true, "ms": true, "dr": true,
}

// Common 2-letter Russian words when typed in EN layout
var forceSwitch2ENtoRU = map[string]bool{
	"yt": true, // не
	"lf": true, // да
	"yf": true, // на
	"jy": true, // он
	"gj": true, // по
	"ns": true, // ты
	"vs": false, // конфликт с vs (versus) - не трогаем
	"ds": true, // вы
	"nj": true, // то
	"pf": true, // за
	"yj": true, // но
	"bp": true, // из
	"jn": true, // от
	"lj": true, // до
	"dj": true, // во
	"cj": true, // со
	"ye": true, // ну
	"kb": true, // ли
	",s": true, // бы
	";t": true, // же
	"ne": true, // ту
	"jr": true, // ок
}

// Common 2-letter English words when typed in RU layout
var forceSwitch2RUtoEN = map[string]bool{
	"рш": true, // hi
	"тщ": true, // no
	"пщ": true, // go
	"вщ": true, // do
	"ша": true, // if
	"шт": true, // in
	"шы": true, // is
	"ше": true, // it
	"ещ": true, // to
	"ща": true, // of
	"щт": true, // on
	"щк": true, // or
	"гз": true, // up
	"ьн": true, // my
	"ьу": true, // me
	"цу": true, // we
	"ру": true, // he
	"ин": true, // by
	"фы": true, // as
	"фе": true, // at
	"щл": true, // ok
}

func (d *Detector) ShouldSwitch(keys []KeyPress, curLang Lang) (Lang, bool) {
	if len(keys) < 2 {
		return curLang, false
	}

	curStr := wordToString(keys, curLang)
	altLang := LangRU
	if curLang == LangRU {
		altLang = LangEN
	}
	altStr := wordToString(keys, altLang)

	curLower := strings.ToLower(curStr)
	altLower := strings.ToLower(altStr)

	// 2-letter handling
	if len(keys) == 2 {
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

	// Skip ALL-CAPS abbreviations in EN unless they contain non-letter OEM keys (like [, ], ;, ', ,, .)
	if isAllUpper(curStr) && !hasNonLetterOEM(keys, curLang) {
		return curLang, false
	}

	// 1. Dictionary check
	if curLang == LangEN {
		if hasWord(d.enHashes, curLower) {
			return curLang, false
		}
		if hasWord(d.ruHashes, altLower) {
			return LangRU, true
		}
	} else {
		if hasWord(d.ruHashes, curLower) {
			return curLang, false
		}
		if hasWord(d.enHashes, altLower) {
			return LangEN, true
		}
	}

	// 2. Heuristics for words not in dictionary (rare forms, slang, typos)
	if curLang == LangEN {
		// Check if word contains RU-only OEM letters like х, ъ, ж, э, б, ю, ё
		// (except valid English apostrophe contractions like don't, it's, i'm, we're, etc.)
		if hasNonLetterOEM(keys, LangEN) && !isLikelyEnglishContraction(curLower) {
			if hasRuVowel(altLower) {
				return LangRU, true
			}
		}
		// No EN vowels in >=4 letter word, but has RU vowels when converted
		if len([]rune(curLower)) >= 4 && !hasEnVowel(curLower) && hasRuVowel(altLower) {
			return LangRU, true
		}
		// Impossible EN clusters
		if hasImpossibleEN(curLower) && hasRuVowel(altLower) {
			return LangRU, true
		}
	} else {
		// RU word starting with ъ, ь, ы is almost certainly EN
		runes := []rune(curLower)
		if len(runes) >= 3 && (runes[0] == 'ъ' || runes[0] == 'ь' || runes[0] == 'ы') && hasEnVowel(altLower) {
			return LangEN, true
		}
		// No RU vowels in >=3 letter word, but has EN vowels when converted
		if len(runes) >= 3 && !hasRuVowel(curLower) && hasEnVowel(altLower) {
			return LangEN, true
		}
		// Impossible RU clusters
		if hasImpossibleRU(curLower) && hasEnVowel(altLower) {
			return LangEN, true
		}
	}

	return curLang, false
}

// ShouldSwitchLive performs high-confidence mid-word layout detection while typing
// (without waiting for Space/Enter/Tab), avoiding false positives on valid prefixes.
func (d *Detector) ShouldSwitchLive(keys []KeyPress, curLang Lang) (Lang, bool) {
	if len(keys) < 3 {
		return curLang, false
	}

	curStr := wordToString(keys, curLang)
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
		if d.userEN[curLower] || hasWord(d.enHashes, curLower) {
			return curLang, false
		}
		// Skip common lowercase tech prefixes without vowels (http, html, ctrl, etc.)
		switch curLower {
		case "http", "https", "html", "scss", "ctrl":
			return curLang, false
		}
		// Skip if ending with apostrophe (could be don't, it's, i'm, etc.)
		if strings.HasSuffix(curLower, "'") || isLikelyEnglishContraction(curLower) {
			return curLang, false
		}
		if hasNonLetterOEM(keys, LangEN) && hasRuVowel(altLower) {
			return LangRU, true
		}
		if hasImpossibleEN(curLower) && hasRuVowel(altLower) {
			return LangRU, true
		}
		if len([]rune(curLower)) >= 4 && !hasEnVowel(curLower) && hasRuVowel(altLower) {
			return LangRU, true
		}
	} else if curLang == LangRU {
		if d.userRU[curLower] || hasWord(d.ruHashes, curLower) {
			return curLang, false
		}
		runes := []rune(curLower)
		if (runes[0] == 'ъ' || runes[0] == 'ь' || runes[0] == 'ы') && hasEnVowel(altLower) {
			return LangEN, true
		}
		if hasImpossibleRU(curLower) && hasEnVowel(altLower) {
			return LangEN, true
		}
		if !hasRuVowel(curLower) && hasEnVowel(altLower) {
			return LangEN, true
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

var impossibleENPrefixes = []string{
	"ghb", "ghj", "ctq", "rfr", "xtk", "pfq", "dtcm", "rjulf", "njulf",
	"zdy", "cjd", "gjv", "rfp", "dtl", "xnj", "djn", "ytv", "jly", "vjq",
	"ndj", "cdj", "xfc", "uhf", "ghf", "gjc", "rnj", "gjx", "gjz", "gjg",
	"gjl", "gjr", "gjn", "gjd", "gjh", "ghl", "ghv", "ghp", "gfh", "pfy",
	"pfv", "pfd", "pfc", "pfu", "pfr", "pfp", "pfh", "pfj", "pfn", "pfz",
}

func hasImpossibleEN(s string) bool {
	for _, p := range impossibleENPrefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

var impossibleRUPatterns = []string{
	"щк", "йц", "фз", "ьу", "ьф", "тщ", "пщ", "вщ", "кш", "дш", "зк",
	"рудд", "цщк", "ыйд", "пше", "срф", "знер", "тз", "пл",
}

func hasImpossibleRU(s string) bool {
	for _, p := range impossibleRUPatterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}
