package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

type AutoCorrector struct {
	mu        sync.RWMutex
	detector  *Detector
	rulesEN   map[string]string
	rulesRU   map[string]string
	userRules map[string]string
	nowFunc   func() time.Time
}

// Pronouns/adverbs that take mandatory hyphens with -то, -либо, -нибудь
var ruHyphenParticleStems = map[string]bool{
	"кто": true, "кого": true, "кому": true, "кем": true, "ком": true,
	"что": true, "чего": true, "чему": true, "чем": true,
	"где": true, "куда": true, "откуда": true, "когда": true,
	"как": true, "почему": true, "зачем": true,
	"какой": true, "какая": true, "какое": true, "какие": true,
	"какого": true, "какому": true, "каким": true, "каком": true,
	"какую": true, "каких": true, "какими": true,
	"чей": true, "чья": true, "чье": true, "чьё": true, "чьи": true,
	"чьего": true, "чьему": true, "чьим": true, "чьем": true, "чьём": true,
	"чью": true, "чьих": true, "чьими": true,
	"сколько": true, "скольких": true, "скольким": true, "сколькими": true,
}

// Stems that take mandatory hyphen after "кое-"
var ruKoeStems = map[string]bool{
	"как": true, "где": true, "куда": true, "откуда": true, "когда": true,
	"кто": true, "кого": true, "кому": true, "кем": true, "ком": true,
	"что": true, "чего": true, "чему": true, "чем": true,
	"какой": true, "какая": true, "какое": true, "какие": true,
	"какого": true, "какому": true, "каким": true, "каком": true,
	"какую": true, "каких": true, "какими": true,
}

var defaultTypoRulesRU = map[string]string{
	// Frequent Russian hyphenated adverbs / prepositions / particles
	"помоему":       "по-моему",
	"потвоему":      "по-твоему",
	"понашему":      "по-нашему",
	"повашему":      "по-вашему",
	"посвоему":      "по-своему",
	"попрежнему":    "по-прежнему",
	"поновому":      "по-новому",
	"постарому":     "по-старому",
	"поразному":     "по-разному",
	"порусски":      "по-русски",
	"поанглийски":   "по-английски",
	"понемецки":     "по-немецки",
	"пофранцузски":  "по-французски",
	"похорошему":    "по-хорошему",
	"поплохому":     "по-плохому",
	"подоброму":     "по-доброму",
	"почеловечески": "по-человечески",
	"понастоящему":  "по-настоящему",
	"повидимому":    "по-видимому",
	"вопервых":      "во-первых",
	"вовторых":      "во-вторых",
	"втретьих":      "в-третьих",
	"вчетвертых":    "в-четвертых",
	"вчетвёртых":    "в-четвёртых",
	"впятых":        "в-пятых",
	"всетаки":       "всё-таки",
	"всётаки":       "всё-таки",
	"изза":          "из-за",
	"изпод":         "из-под",
	"чутьчуть":      "чуть-чуть",
	"елееле":        "еле-еле",
	"давнымдавно":   "давным-давно",
	"малопомалу":    "мало-помалу",
	"точьвточь":     "точь-в-точь",

	// Frequent Russian keyboard typos & common spelling mistakes
	"привте":       "привет",
	"просот":       "просто",
	"чотбы":        "чтобы",
	"сейачс":       "сейчас",
	"потмоу":       "потому",
	"сегдоня":      "сегодня",
	"спаисбо":      "спасибо",
	"хооршо":       "хорошо",
	"коенчно":      "конечно",
	"толкьо":       "только",
	"монжо":        "можно",
	"нунжо":        "нужно",
	"буедт":        "будет",
	"очнеь":        "очень",
	"болшье":       "больше",
	"чеолвек":      "человек",
	"сдеалть":      "сделать",
	"пожлауйста":   "пожалуйста",
	"пожалуста":    "пожалуйста",
	"здравсвуйте":  "здравствуйте",
	"здраствуйте":  "здравствуйте",
	"кстаит":       "кстати",
	"следущий":     "следующий",
	"извените":     "извините",
	"будующее":     "будущее",
	"черезчур":     "чересчур",
	"девченка":     "девчонка",
	"програмист":   "программист",
	"коментарий":   "комментарий",
	"оффициальный": "официальный",
	"акаунт":       "аккаунт",
	"подержка":     "поддержка",
	"приложеине":   "приложение",
	"обновлеине":   "обновление",
	"настройик":    "настройки",
	"сообщние":     "сообщение",
	"количесво":    "количество",
}

var defaultTypoRulesEN = map[string]string{
	// Unambiguous English apostrophe contractions
	"dont":     "don't",
	"doesnt":   "doesn't",
	"didnt":    "didn't",
	"isnt":     "isn't",
	"arent":    "aren't",
	"wasnt":    "wasn't",
	"werent":   "weren't",
	"havent":   "haven't",
	"hasnt":    "hasn't",
	"hadnt":    "hadn't",
	"wouldnt":  "wouldn't",
	"couldnt":  "couldn't",
	"shouldnt": "shouldn't",
	"youre":    "you're",
	"youve":    "you've",
	"youll":    "you'll",
	"youd":     "you'd",
	"theyre":   "they're",
	"theyve":   "they've",
	"theyll":   "they'll",
	"theyd":    "they'd",
	"weve":     "we've",
	"thats":    "that's",
	"whats":    "what's",
	"wheres":   "where's",
	"heres":    "here's",
	"theres":   "there's",
	"couldve":  "could've",
	"wouldve":  "would've",
	"shouldve": "should've",
	"ive":      "I've",

	// Frequent English typos
	"teh":         "the",
	"hte":         "the",
	"adn":         "and",
	"taht":        "that",
	"wiht":        "with",
	"waht":        "what",
	"tihs":        "this",
	"thier":       "their",
	"recieve":     "receive",
	"becuase":     "because",
	"definately":  "definitely",
	"seperate":    "separate",
	"occured":     "occurred",
	"untill":      "until",
	"wich":        "which",
	"accomodate":  "accommodate",
	"enviroment":  "environment",
	"goverment":   "government",
	"independant": "independent",
	"managment":   "management",
	"neccessary":  "necessary",
	"recomend":    "recommend",
	"sucessful":   "successful",
	"tommorow":    "tomorrow",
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
	const template = "# Пользовательские правила автоисправления и сниппеты GoSwitch\n" +
		"# Формат: триггер -> замена (или триггер=замена)\n" +
		"# Строки, начинающиеся с # или //, игнорируются.\n" +
		"# Поддерживаемые переменные в заменах: {date}, {isodate}, {time}, {datetime}\n" +
		"# Примеры:\n" +
		"# привте -> привет\n" +
		"# какойто -> какой-то\n" +
		"# ;mail -> name@example.com\n" +
		"# ;date -> {date}\n" +
		"# ;sign -> С уважением, Иван\n"
	_ = os.WriteFile(path, []byte(template), 0644)
}

var builtinSnippets = map[string]string{
	";date":     "{date}",
	";isodate":  "{isodate}",
	";time":     "{time}",
	";datetime": "{datetime}",
	";now":      "{datetime}",
}

func NewAutoCorrector(det *Detector) *AutoCorrector {
	return &AutoCorrector{
		detector:  det,
		rulesEN:   defaultTypoRulesEN,
		rulesRU:   defaultTypoRulesRU,
		userRules: make(map[string]string),
		nowFunc:   time.Now,
	}
}

func (ac *AutoCorrector) expandPlaceholders(s string) string {
	if !strings.ContainsRune(s, '{') {
		return s
	}
	now := time.Now()
	if ac != nil && ac.nowFunc != nil {
		now = ac.nowFunc()
	}
	r := strings.NewReplacer(
		"{date}", now.Format("02.01.2006"),
		"{isodate}", now.Format("2006-01-02"),
		"{time}", now.Format("15:04"),
		"{datetime}", now.Format("02.01.2006 15:04"),
	)
	return r.Replace(s)
}

// HasSnippetOrUserRule returns true if raw matches a user rule or built-in snippet trigger,
// so layout auto-switching will not hijack triggers like ";date" or ";mail".
func (ac *AutoCorrector) HasSnippetOrUserRule(raw string) bool {
	if ac == nil || raw == "" {
		return false
	}
	low := strings.ToLower(raw)
	ac.mu.RLock()
	_, ok := ac.userRules[low]
	ac.mu.RUnlock()
	if ok {
		return true
	}
	_, ok = builtinSnippets[low]
	return ok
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

func (ac *AutoCorrector) ReloadUserRules(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			ac.mu.Lock()
			ac.userRules = make(map[string]string)
			ac.mu.Unlock()
			return nil
		}
		return err
	}
	defer f.Close()

	parsed := parseUserRules(f)
	ac.mu.Lock()
	ac.userRules = parsed
	ac.mu.Unlock()
	return nil
}

func parseUserRules(r io.Reader) map[string]string {
	rules := make(map[string]string)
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
			rules[strings.ToLower(left)] = right
		}
	}
	return rules
}

func (ac *AutoCorrector) LoadUserRulesFromReader(r io.Reader) error {
	parsed := parseUserRules(r)
	ac.mu.Lock()
	for k, v := range parsed {
		ac.userRules[k] = v
	}
	ac.mu.Unlock()
	return nil
}

// fixRussianHyphen inserts a missing hyphen for Russian particles (-то, -либо, -нибудь) and prefix (кое-).
func fixRussianHyphen(lower string) (string, bool) {
	for _, suf := range []string{"нибудь", "либо", "то"} {
		if strings.HasSuffix(lower, suf) && len(lower) > len(suf) {
			stem := lower[:len(lower)-len(suf)]
			if ruHyphenParticleStems[stem] {
				return stem + "-" + suf, true
			}
		}
	}
	if strings.HasPrefix(lower, "кое") && len(lower) > len("кое") {
		stem := lower[len("кое"):]
		if ruKoeStems[stem] {
			return "кое-" + stem, true
		}
	}
	return "", false
}

// Correct inspects a completed word (in curLang) and returns a corrected replacement if an
// obvious case error (ПРивет -> Привет, пРИВЕТ -> Привет), snippet (;date -> 22.12.2026),
// missing hyphen (какойто -> какой-то), missing apostrophe (dont -> don't),
// or typo (привте -> привет, приивет -> привет) is detected.
func (ac *AutoCorrector) Correct(keys []KeyPress, curLang Lang) (string, bool) {
	if ac == nil || len(keys) < 2 {
		return "", false
	}

	raw := wordToString(keys, curLang)
	rawLower := strings.ToLower(raw)

	// 0. Raw user snippet/rule triggers (supports symbols like ";mail", ";date", "/sig")
	ac.mu.RLock()
	rawUserRepl, hasRawUser := ac.userRules[rawLower]
	ac.mu.RUnlock()
	if hasRawUser {
		expanded := ac.expandPlaceholders(rawUserRepl)
		// Preserve case only for pure-letter triggers; snippets with symbols expand verbatim
		if isPureLetters(raw) {
			expanded = matchCase(raw, expanded)
		}
		if expanded != raw {
			return expanded, true
		}
		return "", false
	}
	if builtinRepl, ok := builtinSnippets[rawLower]; ok {
		expanded := ac.expandPlaceholders(builtinRepl)
		if expanded != raw {
			return expanded, true
		}
		return "", false
	}

	if len(keys) < 3 {
		return "", false
	}

	// In RU layout, convert slash dates (e.g. typed via Numpad '/' or Shift+\): 24/12/2026 -> 24.12.2026
	if curLang == LangRU && strings.ContainsRune(raw, '/') {
		sIdx, eIdx := 0, len(keys)
		for sIdx < eIdx && isOuterPunctKey(keys[sIdx], LangRU) && keys[sIdx].RU != '/' {
			sIdx++
		}
		for eIdx > sIdx && isOuterPunctKey(keys[eIdx-1], LangRU) && keys[eIdx-1].RU != '/' {
			eIdx--
		}
		coreDate := wordToString(keys[sIdx:eIdx], LangRU)
		if isSlashDate(coreDate) {
			return wordToString(keys[:sIdx], LangRU) + strings.ReplaceAll(coreDate, "/", ".") + wordToString(keys[eIdx:], LangRU), true
		}
	}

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

	// 1. User-defined explicit autocorrect rules on punctuation-trimmed word
	ac.mu.RLock()
	userRepl, hasUserRepl := ac.userRules[coreLower]
	ac.mu.RUnlock()
	if hasUserRepl {
		fixed := matchCase(coreStr, ac.expandPlaceholders(userRepl))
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

	// Skip ALL-CAPS abbreviations for typo/hyphen correction
	if isAllUpper(coreStr) {
		return "", false
	}

	// Respect user_dict.txt words (never autocorrect explicitly protected user words)
	if ac.detector != nil {
		if curLang == LangEN && ac.detector.IsUserWord(LangEN, coreLower) {
			return "", false
		}
		if curLang == LangRU && ac.detector.IsUserWord(LangRU, coreLower) {
			return "", false
		}
	}

	// 3. Russian hyphenated particles/prefixes (-то, -либо, -нибудь, кое-)
	if curLang == LangRU {
		if repl, ok := fixRussianHyphen(coreLower); ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	}

	// 4. Built-in high-confidence typo, hyphen, and apostrophe rules
	//    (checked before dictionary skip because subtitle dicts contain "dont", "здраствуйте", etc.)
	if curLang == LangRU {
		if repl, ok := ac.rulesRU[coreLower]; ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	} else if curLang == LangEN {
		if repl, ok := ac.rulesEN[coreLower]; ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	}

	// Never run heuristic edits on known dictionary words
	if ac.detector != nil && ac.detector.hasWord(curLang, coreLower) {
		return "", false
	}

	// 5. Unambiguous adjacent-letter transposition (Damerau-Levenshtein swap, len >= 4)
	if ac.detector != nil && len(coreRunes) >= 4 {
		if repl, ok := ac.findUnambiguousTransposition(coreLower, curLang); ok {
			return prefixStr + matchCase(coreStr, repl) + suffixStr, true
		}
	}

	// 6. Unambiguous accidental doubled/tripled letter (e.g. "приивет" -> "привет", "helllo" -> "hello", len >= 5)
	if ac.detector != nil && len(coreRunes) >= 5 {
		if repl, ok := ac.findExtraLetterFix(coreLower, curLang); ok {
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

func (ac *AutoCorrector) findExtraLetterFix(lower string, lang Lang) (string, bool) {
	runes := []rune(lower)
	n := len(runes)
	if n < 5 || n > 24 {
		return "", false
	}

	const maxRank = 10000
	var bestWord string
	var bestRank uint32 = maxRank + 1
	matchCount := 0
	seen := make(map[string]bool)

	buf := make([]rune, n-1)
	for i := 0; i < n-1; i++ {
		if runes[i] != runes[i+1] {
			continue
		}
		copy(buf[:i], runes[:i])
		copy(buf[i:], runes[i+1:])
		cand := string(buf)
		if seen[cand] {
			continue
		}
		seen[cand] = true
		if rank, ok := ac.detector.wordRank(lang, cand); ok && rank <= maxRank {
			matchCount++
			if rank < bestRank {
				bestRank = rank
				bestWord = cand
			}
		}
	}

	if matchCount == 1 {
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

func isPureLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// shouldExpectSentenceCap returns true if a completed word ends a sentence ('.', '!', '?')
// and is not an abbreviation, ellipsis, version, or filename/URL.
func shouldExpectSentenceCap(word string) bool {
	runes := []rune(strings.TrimSpace(word))
	n := len(runes)
	if n < 3 {
		return false
	}
	last := runes[n-1]
	if last != '.' && last != '!' && last != '?' {
		return false
	}
	// Ellipsis (".." / "...") or repeated punctuation ("?!") -> still ok for "?!" / "!!", skip ".."
	if last == '.' && runes[n-2] == '.' {
		return false
	}
	// Must have at least 2 letters before the punctuation (skips "г.", "д.", "т.", "v1.")
	letterCount := 0
	for i := 0; i < n-1; i++ {
		r := runes[i]
		if unicode.IsLetter(r) {
			letterCount++
		} else if r == '.' || r == '/' || r == '\\' || r == '@' || r == '_' {
			// Skip abbreviations/filenames/URLs like "т.д.", "e.g.", "file.go", "user@mail."
			return false
		}
	}
	if letterCount < 2 {
		return false
	}
	// Skip common 2-letter abbreviations ending with '.' (Mr., Dr., Ms., vs., ул., кв., ст., см.)
	if last == '.' && letterCount == 2 {
		return false
	}
	return true
}

// capitalizeFirstRune capitalizes the first rune of a word if it is a lowercase letter
// and the word does not look like a code/URL/number token.
func capitalizeFirstRune(word string) (string, bool) {
	runes := []rune(word)
	if len(runes) < 1 || !unicode.IsLower(runes[0]) {
		return word, false
	}
	// Don't capitalize URLs, emails, paths, snake_case, or CamelCase
	for i, r := range runes {
		if r == '_' || r == '/' || r == '\\' || r == '@' || r == ':' || r == '=' || (r >= '0' && r <= '9') {
			return word, false
		}
		if i > 0 && unicode.IsUpper(r) {
			return word, false
		}
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes), true
}
