package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

type AutoCorrector struct {
	detector  *Detector
	rulesEN   map[string]string
	rulesRU   map[string]string
	userRules map[string]string
}

var defaultTypoRulesRU = map[string]string{
	"привте":     "привет",
	"просот":     "просто",
	"чотбы":      "чтобы",
	"сейачс":     "сейчас",
	"потмоу":     "потому",
	"сегдоня":    "сегодня",
	"спаисбо":    "спасибо",
	"хооршо":     "хорошо",
	"коенчно":    "конечно",
	"толкьо":     "только",
	"монжо":      "можно",
	"нунжо":      "нужно",
	"буедт":      "будет",
	"очнеь":      "очень",
	"болшье":     "больше",
	"чеолвек":    "человек",
	"сдеалть":    "сделать",
	"пожлауйста": "пожалуйста",
	"здравсвуйте": "здравствуйте",
	"кстаит":     "кстати",
	"понятнo":    "понятно",
}

var defaultTypoRulesEN = map[string]string{
	"teh":        "the",
	"hte":        "the",
	"adn":        "and",
	"taht":       "that",
	"wiht":       "with",
	"waht":       "what",
	"tihs":       "this",
	"thier":      "their",
	"recieve":    "receive",
	"becuase":    "because",
	"definately": "definitely",
	"seperate":   "separate",
	"occured":    "occurred",
	"untill":     "until",
	"wich":       "which",
	"accomodate": "accommodate",
	"enviroment": "environment",
	"goverment":  "government",
	"independant": "independent",
	"managment":  "management",
	"neccessary": "necessary",
	"recomend":   "recommend",
	"sucessful":  "successful",
	"tommorow":   "tomorrow",
}

func getAutoCorrectPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "autocorrect.txt"
	}
	return filepath.Join(filepath.Dir(exe), "autocorrect.txt")
}

func ensureDefaultAutoCorrectFile(path string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	const template = "# Пользовательские правила автоисправления GoSwitch\n" +
		"# Формат: опечатка -> исправление (или опечатка=исправление)\n" +
		"# Строки, начинающиеся с # или //, игнорируются.\n" +
		"# Примеры:\n" +
		"# привте -> привет\n" +
		"# teh -> the\n"
	_ = os.WriteFile(path, []byte(template), 0644)
}

func NewAutoCorrector(det *Detector) *AutoCorrector {
	return &AutoCorrector{
		detector:  det,
		rulesEN:   defaultTypoRulesEN,
		rulesRU:   defaultTypoRulesRU,
		userRules: make(map[string]string),
	}
}

func (ac *AutoCorrector) LoadUserRules(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	return ac.LoadUserRulesFromReader(f)
}

func (ac *AutoCorrector) LoadUserRulesFromReader(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		var left, right string
		if idx := strings.Index(line, "->"); idx != -1 {
			left = strings.TrimSpace(line[:idx])
			right = strings.TrimSpace(line[idx+2:])
		} else if idx := strings.Index(line, "="); idx != -1 {
			left = strings.TrimSpace(line[:idx])
			right = strings.TrimSpace(line[idx+1:])
		}
		if left != "" && right != "" {
			ac.userRules[strings.ToLower(left)] = right
		}
	}
	return scanner.Err()
}

// Correct inspects a completed word (in curLang) and returns a corrected replacement if an
// obvious case error (ПРивет -> Привет, пРИВЕТ -> Привет) or typo (привте -> привет) is detected.
func (ac *AutoCorrector) Correct(keys []KeyPress, curLang Lang) (string, bool) {
	if ac == nil || len(keys) < 3 {
		return "", false
	}

	raw := wordToString(keys, curLang)
	if isCodeOrLiteralToken(keys, raw, curLang) {
		return "", false
	}

	// Preserve outer punctuation if present
	start := 0
	end := len(keys)
	for start < end && isOuterPunctKey(keys[start], curLang) {
		start++
	}
	for end > start && isOuterPunctKey(keys[end-1], curLang) {
		end--
	}
	if end-start < 3 {
		return "", false
	}

	prefixStr := wordToString(keys[:start], curLang)
	coreStr := wordToString(keys[start:end], curLang)
	suffixStr := wordToString(keys[end:], curLang)

	// Must be pure letters in the core word
	coreRunes := []rune(coreStr)
	for _, r := range coreRunes {
		if !unicode.IsLetter(r) {
			return "", false
		}
	}

	coreLower := strings.ToLower(coreStr)

	// 1. User-defined explicit autocorrect rules (highest priority)
	if repl, ok := ac.userRules[coreLower]; ok {
		fixed := matchCase(coreStr, repl)
		if fixed != coreStr {
			return prefixStr + fixed + suffixStr, true
		}
		return "", false
	}

	// 2. Fix accidental double-initial-capital (ПРивет -> Привет, HEllo -> Hello)
	//    and CapsLock inversion (пРИВЕТ -> Привет, hELLO -> Hello)
	if fixedCase, ok := ac.fixCaseError(coreRunes, coreLower, curLang); ok {
		return prefixStr + fixedCase + suffixStr, true
	}

	// Skip ALL-CAPS abbreviations for typo correction
	if isAllUpper(coreStr) {
		return "", false
	}

	// Never autocorrect words in user dictionary or known dictionary words
	if ac.detector != nil {
		if curLang == LangEN && (ac.detector.userEN[coreLower] || ac.detector.hasWord(LangEN, coreLower)) {
			return "", false
		}
		if curLang == LangRU && (ac.detector.userRU[coreLower] || ac.detector.hasWord(LangRU, coreLower)) {
			return "", false
		}
	}

	// 3. Built-in high-confidence typo rules
	if curLang == LangRU {
		if repl, ok := ac.rulesRU[coreLower]; ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	} else if curLang == LangEN {
		if repl, ok := ac.rulesEN[coreLower]; ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	}

	// 4. Unambiguous adjacent-letter transposition (Damerau-Levenshtein swap, len >= 4)
	if ac.detector != nil && len(coreRunes) >= 4 {
		if repl, ok := ac.findUnambiguousTransposition(coreLower, curLang); ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	}

	return "", false
}

func (ac *AutoCorrector) fixCaseError(runes []rune, lower string, curLang Lang) (string, bool) {
	n := len(runes)
	if n < 3 {
		return "", false
	}

	// Case A: Double initial capital: "ПРивет" -> "Привет", "HEllo" -> "Hello"
	if unicode.IsUpper(runes[0]) && unicode.IsUpper(runes[1]) {
		allRestLower := true
		for i := 2; i < n; i++ {
			if !unicode.IsLower(runes[i]) {
				allRestLower = false
				break
			}
		}
		if allRestLower {
			// For 3-letter words (like "IDs", "PRs", "MHz"), require known dict word and not ending with 's' in EN
			if n == 3 {
				if curLang == LangEN && (runes[2] == 's' || lower == "mhz" || lower == "ghz" || lower == "khz") {
					return "", false
				}
				if ac.detector == nil || !ac.detector.hasWord(curLang, lower) {
					return "", false
				}
			}
			out := make([]rune, n)
			out[0] = runes[0]
			for i := 1; i < n; i++ {
				out[i] = unicode.ToLower(runes[i])
			}
			return string(out), true
		}
	}

	// Case B: Accidental CapsLock inversion: "пРИВЕТ" -> "Привет", "hELLO" -> "Hello"
	if unicode.IsLower(runes[0]) {
		allRestUpper := true
		for i := 1; i < n; i++ {
			if !unicode.IsUpper(runes[i]) {
				allRestUpper = false
				break
			}
		}
		if allRestUpper {
			if lower == "ios" {
				return "", false
			}
			if n == 3 && (ac.detector == nil || !ac.detector.hasWord(curLang, lower)) {
				return "", false
			}
			out := make([]rune, n)
			out[0] = unicode.ToUpper(runes[0])
			for i := 1; i < n; i++ {
				out[i] = unicode.ToLower(runes[i])
			}
			return string(out), true
		}
	}

	return "", false
}

func (ac *AutoCorrector) findUnambiguousTransposition(lower string, lang Lang) (string, bool) {
	runes := []rune(lower)
	n := len(runes)
	if n < 4 || n > 24 {
		return "", false
	}

	const maxRank = 15000
	var bestWord string
	var bestRank uint32 = maxRank + 1
	var secondRank uint32 = maxRank + 1
	matchCount := 0

	buf := make([]rune, n)
	copy(buf, runes)
	for i := 0; i < n-1; i++ {
		if buf[i] == buf[i+1] {
			continue
		}
		buf[i], buf[i+1] = buf[i+1], buf[i]
		cand := string(buf)
		if rank, ok := ac.detector.wordRank(lang, cand); ok && rank <= maxRank {
			matchCount++
			if rank < bestRank {
				secondRank = bestRank
				bestRank = rank
				bestWord = cand
			} else if rank < secondRank {
				secondRank = rank
			}
		}
		buf[i], buf[i+1] = buf[i+1], buf[i]
	}

	if matchCount == 1 {
		return bestWord, true
	}
	if matchCount > 1 && bestRank <= 3000 && bestRank*10 <= secondRank {
		return bestWord, true
	}
	return "", false
}

func matchCase(orig, repl string) string {
	origRunes := []rune(orig)
	replRunes := []rune(repl)
	if len(origRunes) == 0 || len(replRunes) == 0 {
		return repl
	}
	if isAllUpper(orig) {
		return strings.ToUpper(repl)
	}
	if unicode.IsUpper(origRunes[0]) {
		replRunes[0] = unicode.ToUpper(replRunes[0])
		return string(replRunes)
	}
	return repl
}
