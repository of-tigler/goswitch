package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func strToKeyPresses(s string, lang Lang) []KeyPress {
	var res []KeyPress
	for _, r := range s {
		found := false
		for vk, m := range keyTable {
			if vk >= 0x60 && vk <= 0x6F {
				continue
			}
			if lang == LangEN {
				if m.en == r {
					kp, _ := mapKey(vk, false, false)
					res = append(res, kp)
					found = true
					break
				}
				if m.enShift == r {
					kp, _ := mapKey(vk, true, false)
					res = append(res, kp)
					found = true
					break
				}
			} else {
				if m.ru == r {
					kp, _ := mapKey(vk, false, false)
					res = append(res, kp)
					found = true
					break
				}
				if m.ruShift == r {
					kp, _ := mapKey(vk, true, false)
					res = append(res, kp)
					found = true
					break
				}
			}
		}
		if !found {
			panic("unmapped rune: " + string(r))
		}
	}
	return res
}

func TestDetector(t *testing.T) {
	det, err := NewDetector()
	if err != nil {
		t.Fatalf("NewDetector failed: %v", err)
	}

	tests := []struct {
		input      string
		curLang    Lang
		wantSwitch bool
		wantLang   Lang
		wantOut    string
	}{
		// Basic EN -> RU
		{"ghbdtn", LangEN, true, LangRU, "привет"},
		{"gjghj,eq", LangEN, true, LangRU, "попробуй"},
		{"cfv", LangEN, true, LangRU, "сам"},
		{"drk.xbnm", LangEN, true, LangRU, "включить"},
		{"dfhbfyn", LangEN, true, LangRU, "вариант"},
		{"lf", LangEN, true, LangRU, "да"},
		{"yt", LangEN, true, LangRU, "не"},

		// Previously missed inflected/long RU words containing y/e/u/i/o/a
		{"rfnfkju", LangEN, true, LangRU, "каталог"},
		{"ghjuhfvvf", LangEN, true, LangRU, "программа"},
		{"ghjuhfvvbcn", LangEN, true, LangRU, "программист"},
		{"ytghfdbkmyj", LangEN, true, LangRU, "неправильно"},
		{"ghj,ktvf", LangEN, true, LangRU, "проблема"},
		{"(ghbdtn)", LangEN, true, LangRU, "(привет)"},
		{"ghbdtn!", LangEN, true, LangRU, "привет!"},

		// Basic RU -> EN
		{"руддщ", LangRU, true, LangEN, "hello"},
		{"пше", LangRU, true, LangEN, "git"},
		{"вщслук", LangRU, true, LangEN, "docker"},
		{"сщьзгеук", LangRU, true, LangEN, "computer"},
		{"кузщышещкн", LangRU, true, LangEN, "repository"},

		// Must NOT false-switch (EN words, punctuation, code, numbers, URLs)
		{"hello", LangEN, false, LangEN, "hello"},
		{"hello.", LangEN, false, LangEN, "hello."},
		{"test,", LangEN, false, LangEN, "test,"},
		{"file.go", LangEN, false, LangEN, "file.go"},
		{"index.html", LangEN, false, LangEN, "index.html"},
		{"obj.id", LangEN, false, LangEN, "obj.id"},
		{"v1.3", LangEN, false, LangEN, "v1.3"},
		{"127.0.0.1", LangEN, false, LangEN, "127.0.0.1"},
		{"my_var", LangEN, false, LangEN, "my_var"},
		{"myFunc", LangEN, false, LangEN, "myFunc"},
		{"GoSwitch", LangEN, false, LangEN, "GoSwitch"},
		{"user@mail.com", LangEN, false, LangEN, "user@mail.com"},
		{"git", LangEN, false, LangEN, "git"},
		{"API", LangEN, false, LangEN, "API"},
		{"don't", LangEN, false, LangEN, "don't"},
		{"ok", LangEN, false, LangEN, "ok"},
		{"cd", LangEN, false, LangEN, "cd"},

		// Must NOT false-switch (RU words that previously triggered broken heuristics)
		{"привет", LangRU, false, LangRU, "привет"},
		{"привет,", LangRU, false, LangRU, "привет,"},
		{"попробуй", LangRU, false, LangRU, "попробуй"},
		{"план", LangRU, false, LangRU, "план"},
		{"плохо", LangRU, false, LangRU, "плохо"},
		{"плюс", LangRU, false, LangRU, "плюс"},
		{"плуг", LangRU, false, LangRU, "плуг"},
		{"сказка", LangRU, false, LangRU, "сказка"},
		{"резко", LangRU, false, LangRU, "резко"},
		{"кладовщик", LangRU, false, LangRU, "кладовщик"},
		{"тщательно", LangRU, false, LangRU, "тщательно"},
		{"подшипник", LangRU, false, LangRU, "подшипник"},
		{"отзыв", LangRU, false, LangRU, "отзыв"},
		{"взгляд", LangRU, false, LangRU, "взгляд"},
		{"мгновенно", LangRU, false, LangRU, "мгновенно"},
		{"сгладить", LangRU, false, LangRU, "сгладить"},
		{"ща", LangRU, false, LangRU, "ща"},
		{"щас", LangRU, false, LangRU, "щас"},
		{"шт", LangRU, false, LangRU, "шт"},
		{"of", LangEN, false, LangEN, "of"},
		{"in", LangEN, false, LangEN, "in"},
	}

	for _, tc := range tests {
		keys := strToKeyPresses(tc.input, tc.curLang)
		gotLang, gotSwitch := det.ShouldSwitch(keys, tc.curLang)
		if gotSwitch != tc.wantSwitch || gotLang != tc.wantLang {
			t.Errorf("input %q (%v): got switch=%v lang=%v, want switch=%v lang=%v",
				tc.input, tc.curLang, gotSwitch, gotLang, tc.wantSwitch, tc.wantLang)
			continue
		}
		if gotSwitch {
			gotOut := wordToString(keys, gotLang)
			if gotOut != tc.wantOut {
				t.Errorf("input %q converted to %q, want %q", tc.input, gotOut, tc.wantOut)
			}
		}
	}
}

func TestUserDict(t *testing.T) {
	det, err := NewDetector()
	if err != nil {
		t.Fatalf("NewDetector failed: %v", err)
	}

	userDictContent := `
# Comment line
// Another comment
kubernetes
докер
lf
`
	if err := det.LoadUserDictFromReader(strings.NewReader(userDictContent)); err != nil {
		t.Fatalf("LoadUserDictFromReader failed: %v", err)
	}

	// "lf" is normally force-switched to "да", but user added it to EN user dict -> should NOT switch
	keys := strToKeyPresses("lf", LangEN)
	if _, gotSwitch := det.ShouldSwitch(keys, LangEN); gotSwitch {
		t.Errorf("expected user_dict EN 2-letter word 'lf' not to switch")
	}

	// "докер" typed in EN layout ("ljrth") -> should switch to RU
	keys = strToKeyPresses("ljrth", LangEN)
	gotLang, gotSwitch := det.ShouldSwitch(keys, LangEN)
	if !gotSwitch || gotLang != LangRU || wordToString(keys, gotLang) != "докер" {
		t.Errorf("expected 'ljrth' -> 'докер' (RU), got switch=%v lang=%v out=%q", gotSwitch, gotLang, wordToString(keys, gotLang))
	}

	// "kubernetes" typed in RU layout ("лгиуктуеуы") -> should switch to EN
	keys = strToKeyPresses("лгиуктуеуы", LangRU)
	gotLang, gotSwitch = det.ShouldSwitch(keys, LangRU)
	if !gotSwitch || gotLang != LangEN || wordToString(keys, gotLang) != "kubernetes" {
		t.Errorf("expected 'лгиуктуеуы' -> 'kubernetes' (EN), got switch=%v lang=%v out=%q", gotSwitch, gotLang, wordToString(keys, gotLang))
	}
}

func TestShouldSwitchLive(t *testing.T) {
	det, err := NewDetector()
	if err != nil {
		t.Fatalf("NewDetector failed: %v", err)
	}

	tests := []struct {
		input      string
		curLang    Lang
		wantSwitch bool
		wantLang   Lang
	}{
		// Should live-switch (high confidence)
		{"ghbd", LangEN, true, LangRU}, // прив (prefix of привет)
		{"drk.", LangEN, true, LangRU}, // вклю (OEM dot)
		{"рудд", LangRU, true, LangEN}, // hell (prefix of hello)

		// Must NOT false live-switch
		{"kub", LangEN, false, LangEN},   // valid EN prefix
		{"don'", LangEN, false, LangEN},  // contraction in progress
		{"foo.", LangEN, false, LangEN},  // trailing dot after EN word
		{"test,", LangEN, false, LangEN}, // trailing comma after EN word
		{"file.", LangEN, false, LangEN}, // filename in progress
		{"v1.3", LangEN, false, LangEN},  // version number
		{"http", LangEN, false, LangEN},  // tech prefix
		{"SQL", LangEN, false, LangEN},   // all-caps abbreviation
		{"hello", LangEN, false, LangEN}, // valid EN word
		{"привет", LangRU, false, LangRU},
		{"взгл", LangRU, false, LangRU}, // prefix of взгляд
		{"мгно", LangRU, false, LangRU}, // prefix of мгновенно
		{"сгла", LangRU, false, LangRU}, // prefix of сгладить
		{"плуг", LangRU, false, LangRU}, // valid RU word with пл
		{"подш", LangRU, false, LangRU}, // prefix of подшипник
		{"резк", LangRU, false, LangRU}, // prefix of резко
	}

	for _, tc := range tests {
		keys := strToKeyPresses(tc.input, tc.curLang)
		gotLang, gotSwitch := det.ShouldSwitchLive(keys, tc.curLang)
		if gotSwitch != tc.wantSwitch || gotLang != tc.wantLang {
			t.Errorf("live(%q, %v): got switch=%v lang=%v, want switch=%v lang=%v",
				tc.input, tc.curLang, gotSwitch, gotLang, tc.wantSwitch, tc.wantLang)
		}
	}
}

func TestAutoCorrect(t *testing.T) {
	det, err := NewDetector()
	if err != nil {
		t.Fatalf("NewDetector failed: %v", err)
	}
	ac := NewAutoCorrector(det)
	if err := ac.LoadUserRulesFromReader(strings.NewReader("спс -> спасибо\n")); err != nil {
		t.Fatalf("LoadUserRulesFromReader failed: %v", err)
	}

	tests := []struct {
		input   string
		curLang Lang
		wantOK  bool
		wantOut string
	}{
		// Double-capital fixes
		{"ПРивет", LangRU, true, "Привет"},
		{"СПасибо", LangRU, true, "Спасибо"},
		{"ЧТо", LangRU, true, "Что"},
		{"HEllo", LangEN, true, "Hello"},
		{"THis", LangEN, true, "This"},

		// CapsLock inversion fixes
		{"пРИВЕТ", LangRU, true, "Привет"},
		{"hELLO", LangEN, true, "Hello"},

		// Russian missing hyphens (-то, -либо, -нибудь, кое-, по-, во-, etc.)
		{"какойто", LangRU, true, "какой-то"},
		{"Какойто", LangRU, true, "Какой-то"},
		{"какаято", LangRU, true, "какая-то"},
		{"какието", LangRU, true, "какие-то"},
		{"чтото", LangRU, true, "что-то"},
		{"ктото", LangRU, true, "кто-то"},
		{"гденибудь", LangRU, true, "где-нибудь"},
		{"ктолибо", LangRU, true, "кто-либо"},
		{"коекак", LangRU, true, "кое-как"},
		{"помоему", LangRU, true, "по-моему"},
		{"порусски", LangRU, true, "по-русски"},
		{"вопервых", LangRU, true, "во-первых"},
		{"всетаки", LangRU, true, "всё-таки"},
		{"изза", LangRU, true, "из-за"},
		{"чутьчуть", LangRU, true, "чуть-чуть"},

		// English missing apostrophes
		{"dont", LangEN, true, "don't"},
		{"Dont", LangEN, true, "Don't"},
		{"doesnt", LangEN, true, "doesn't"},
		{"youre", LangEN, true, "you're"},
		{"thats", LangEN, true, "that's"},
		{"ive", LangEN, true, "I've"},

		// Built-in, transposition, and accidental doubled-letter typo fixes
		{"привте", LangRU, true, "привет"},
		{"Привте", LangRU, true, "Привет"},
		{"приивет", LangRU, true, "привет"},
		{"спасиибо", LangRU, true, "спасибо"},
		{"хороошо", LangRU, true, "хорошо"},
		{"здраствуйте", LangRU, true, "здравствуйте"},
		{"пожалуста", LangRU, true, "пожалуйста"},
		{"следущий", LangRU, true, "следующий"},
		{"извените", LangRU, true, "извините"},
		{"просот", LangRU, true, "просто"},
		{"програмам", LangRU, true, "программа"},
		{"teh", LangEN, true, "the"},
		{"Teh", LangEN, true, "The"},
		{"becuase", LangEN, true, "because"},
		{"helol", LangEN, true, "hello"},
		{"helllo", LangEN, true, "hello"},

		// User custom rule
		{"спс", LangRU, true, "спасибо"},
		{"Спс", LangRU, true, "Спасибо"},

		// Must NOT touch valid words / acronyms / brands / code / non-hyphen words
		{"привет", LangRU, false, ""},
		{"Привет", LangRU, false, ""},
		{"потихоньку", LangRU, false, ""},
		{"лето", LangRU, false, ""},
		{"фото", LangRU, false, ""},
		{"пальто", LangRU, false, ""},
		{"место", LangRU, false, ""},
		{"класс", LangRU, false, ""},
		{"программа", LangRU, false, ""},
		{"hello", LangEN, false, ""},
		{"Hello", LangEN, false, ""},
		{"lets", LangEN, false, ""},
		{"its", LangEN, false, ""},
		{"well", LangEN, false, ""},
		{"were", LangEN, false, ""},
		{"book", LangEN, false, ""},
		{"API", LangEN, false, ""},
		{"IDs", LangEN, false, ""},
		{"MHz", LangEN, false, ""},
		{"GHz", LangEN, false, ""},
		{"iOS", LangEN, false, ""},
		{"iPhone", LangEN, false, ""},
		{"GoSwitch", LangEN, false, ""},
		{"my_var", LangEN, false, ""},
		{"form", LangEN, false, ""},
		{"from", LangEN, false, ""},
	}

	for _, tc := range tests {
		keys := strToKeyPresses(tc.input, tc.curLang)
		gotOut, gotOK := ac.Correct(keys, tc.curLang)
		if gotOK != tc.wantOK || (tc.wantOK && gotOut != tc.wantOut) {
			t.Errorf("Correct(%q, %v): got (%q, %v), want (%q, %v)",
				tc.input, tc.curLang, gotOut, gotOK, tc.wantOut, tc.wantOK)
		}
	}
}

func TestConvertStringLayout(t *testing.T) {
	cases := []struct {
		in       string
		wantOut  string
		wantLang Lang
	}{
		{"Ghbdtn? rfr ltkf&", "Привет, как дела?", LangRU},
		{"Руддщб цщкдв!", "Hello, world!", LangEN},
		{"ghjuhfvvf lkz gthtrk.xtybz", "программа для переключения", LangRU},
	}
	for _, tc := range cases {
		gotOut, gotLang := ConvertStringLayout(tc.in)
		if gotOut != tc.wantOut || gotLang != tc.wantLang {
			t.Errorf("ConvertStringLayout(%q): got (%q, %v), want (%q, %v)",
				tc.in, gotOut, gotLang, tc.wantOut, tc.wantLang)
		}
	}
}

func TestSplitLines(t *testing.T) {
	got := splitLines("mstsc.exe, code.exe\r\n  notepad.exe \n\n", true)
	want := []string{"mstsc.exe", "code.exe", "notepad.exe"}
	if len(got) != len(want) {
		t.Fatalf("splitLines len=%d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("splitLines[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestUpdaterSemverAndBetaChannel(t *testing.T) {
	cases := []struct {
		remote, current string
		wantNewer       bool
	}{
		{"v1.2.1", "v1.2.0", true},
		{"2.0.0", "v1.9.9", true},
		{"v1.2.0", "v1.2.0", false},
		{"v1.1.0", "v1.2.0", false},
		{"v1.4.0-beta.1", "v1.3.2", true},
		{"v1.4.0-beta.2", "v1.4.0-beta.1", true},
		{"v1.4.0-beta.10", "v1.4.0-beta.2", true},
		{"v1.4.0-rc.1", "v1.4.0-beta.9", true},
		{"v1.4.0", "v1.4.0-beta.2", true},
		{"v1.4.0-beta.2", "v1.4.0", false},
		{"v1.4.0-beta.1", "v1.4.0-beta.1", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.remote, tc.current); got != tc.wantNewer {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.remote, tc.current, got, tc.wantNewer)
		}
	}

	// Test stable endpoint
	srvStable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"tag_name":"v9.9.9","assets":[{"name":"GoSwitch.exe","browser_download_url":"http://example.com/GoSwitch.exe"}]}`)
	}))
	defer srvStable.Close()

	ver, dl, hasUpd, err := checkForUpdate(srvStable.URL, "", false)
	if err != nil {
		t.Fatalf("checkForUpdate stable failed: %v", err)
	}
	if !hasUpd || ver != "v9.9.9" || dl != "http://example.com/GoSwitch.exe" {
		t.Errorf("unexpected stable result: ver=%q dl=%q hasUpd=%v", ver, dl, hasUpd)
	}

	// Test beta channel rewriting /releases/latest -> /releases?per_page=10 and selecting newest prerelease
	srvBeta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/releases" {
			fmt.Fprint(w, `[
				{"tag_name":"v9.9.9-beta.2","prerelease":true,"draft":false,"assets":[{"name":"GoSwitch.exe","browser_download_url":"http://example.com/beta2.exe"}]},
				{"tag_name":"v9.9.9-beta.1","prerelease":true,"draft":false,"assets":[{"name":"GoSwitch.exe","browser_download_url":"http://example.com/beta1.exe"}]},
				{"tag_name":"v9.9.8","prerelease":false,"draft":false,"assets":[{"name":"GoSwitch.exe","browser_download_url":"http://example.com/stable.exe"}]}
			]`)
			return
		}
		fmt.Fprint(w, `{"tag_name":"v9.9.8","prerelease":false,"assets":[{"name":"GoSwitch.exe","browser_download_url":"http://example.com/stable.exe"}]}`)
	}))
	defer srvBeta.Close()

	ver, dl, hasUpd, err = checkForUpdate(srvBeta.URL+"/releases/latest", "", true)
	if err != nil {
		t.Fatalf("checkForUpdate beta failed: %v", err)
	}
	if !hasUpd || ver != "v9.9.9-beta.2" || dl != "http://example.com/beta2.exe" {
		t.Errorf("unexpected beta result: ver=%q dl=%q hasUpd=%v", ver, dl, hasUpd)
	}

	// Same server with betaChannel=false should return stable v9.9.8
	ver, dl, hasUpd, err = checkForUpdate(srvBeta.URL+"/releases/latest", "", false)
	if err != nil {
		t.Fatalf("checkForUpdate non-beta failed: %v", err)
	}
	if !hasUpd || ver != "v9.9.8" || dl != "http://example.com/stable.exe" {
		t.Errorf("unexpected non-beta result: ver=%q dl=%q hasUpd=%v", ver, dl, hasUpd)
	}
}

func TestSymbolMapping(t *testing.T) {
	cases := []struct {
		vk     uint32
		shift  bool
		wantEN rune
		wantRU rune
	}{
		{0x32, true, '@', '"'},  // Shift+2
		{0x33, true, '#', '№'},  // Shift+3
		{0x34, true, '$', ';'},  // Shift+4
		{0x36, true, '^', ':'},  // Shift+6
		{0x37, true, '&', '?'},  // Shift+7
		{0xBF, false, '/', '.'}, // OEM_2
		{0xBF, true, '?', ','},  // Shift+OEM_2
		{0xDC, true, '|', '/'},  // Shift+OEM_5
	}
	for _, tc := range cases {
		kp, ok := mapKey(tc.vk, tc.shift, false)
		if !ok {
			t.Fatalf("mapKey(0x%X, shift=%v) returned ok=false", tc.vk, tc.shift)
		}
		if kp.EN != tc.wantEN || kp.RU != tc.wantRU {
			t.Errorf("mapKey(0x%X, shift=%v): got EN=%q RU=%q, want EN=%q RU=%q",
				tc.vk, tc.shift, kp.EN, kp.RU, tc.wantEN, tc.wantRU)
		}
	}
}

func TestSnippets(t *testing.T) {
	det, err := NewDetector()
	if err != nil {
		t.Fatalf("NewDetector failed: %v", err)
	}
	ac := NewAutoCorrector(det)
	fixedTime := time.Date(2026, 12, 22, 14, 35, 0, 0, time.UTC)
	ac.nowFunc = func() time.Time { return fixedTime }

	rules := `
;mail -> user@example.com
;sign -> С уважением ({date})
`
	if err := ac.LoadUserRulesFromReader(strings.NewReader(rules)); err != nil {
		t.Fatalf("LoadUserRulesFromReader failed: %v", err)
	}

	cases := []struct {
		input   string
		lang    Lang
		wantOut string
	}{
		{";date", LangEN, "22.12.2026"},
		{";isodate", LangEN, "2026-12-22"},
		{";time", LangEN, "14:35"},
		{";now", LangEN, "22.12.2026 14:35"},
		{";mail", LangEN, "user@example.com"},
		{";sign", LangEN, "С уважением (22.12.2026)"},
	}
	for _, tc := range cases {
		if !ac.HasSnippetOrUserRule(tc.input) {
			t.Errorf("HasSnippetOrUserRule(%q) = false, want true", tc.input)
		}
		keys := strToKeyPresses(tc.input, tc.lang)
		got, ok := ac.Correct(keys, tc.lang)
		if !ok || got != tc.wantOut {
			t.Errorf("snippet(%q): got (%q, %v), want (%q, true)", tc.input, got, ok, tc.wantOut)
		}
	}
}

func TestSentenceCapitalization(t *testing.T) {
	expectTrue := []string{"привет.", "дела?", "супер!", "hello.", "done!"}
	for _, w := range expectTrue {
		if !shouldExpectSentenceCap(w) {
			t.Errorf("shouldExpectSentenceCap(%q) = false, want true", w)
		}
	}
	expectFalse := []string{"привет", "...", "т.д.", "e.g.", "file.go", "Mr.", "Dr.", "г.", "ул.", "v1."}
	for _, w := range expectFalse {
		if shouldExpectSentenceCap(w) {
			t.Errorf("shouldExpectSentenceCap(%q) = true, want false", w)
		}
	}

	if got, ok := capitalizeFirstRune("как"); !ok || got != "Как" {
		t.Errorf("capitalizeFirstRune('как') = (%q, %v), want ('Как', true)", got, ok)
	}
	if got, ok := capitalizeFirstRune("hello"); !ok || got != "Hello" {
		t.Errorf("capitalizeFirstRune('hello') = (%q, %v), want ('Hello', true)", got, ok)
	}
	for _, skip := range []string{"Как", "my_var", "myFunc", "http://a", "v1"} {
		if _, ok := capitalizeFirstRune(skip); ok {
			t.Errorf("capitalizeFirstRune(%q) should return ok=false", skip)
		}
	}
}

func TestToggleStringCase(t *testing.T) {
	s1 := ToggleStringCase("привет мир")
	if s1 != "ПРИВЕТ МИР" {
		t.Fatalf("step 1: got %q, want %q", s1, "ПРИВЕТ МИР")
	}
	s2 := ToggleStringCase(s1)
	if s2 != "Привет мир" {
		t.Fatalf("step 2: got %q, want %q", s2, "Привет мир")
	}
	s3 := ToggleStringCase(s2)
	if s3 != "привет мир" {
		t.Fatalf("step 3: got %q, want %q", s3, "привет мир")
	}
	if got := ToggleStringCase("ПРИВЕТ. КАК ДЕЛА?"); got != "Привет. Как дела?" {
		t.Errorf("multi-sentence: got %q, want %q", got, "Привет. Как дела?")
	}
}

func TestDateSlashConversion(t *testing.T) {
	det, err := NewDetector()
	if err != nil {
		t.Fatalf("NewDetector failed: %v", err)
	}
	ac := NewAutoCorrector(det)

	// EN layout: 24/12/2026 -> 24.12.2026 (switches to RU)
	for _, tc := range []struct {
		in      string
		wantOut string
	}{
		{"24/12/2026", "24.12.2026"},
		{"24/10/2026", "24.10.2026"},
		{"01/05/26", "01.05.26"},
		{"5/9/2026", "5.9.2026"},
		{"(24/12/2026)", "(24.12.2026)"},
	} {
		keys := strToKeyPresses(tc.in, LangEN)
		gotLang, gotSwitch := det.ShouldSwitch(keys, LangEN)
		if !gotSwitch || gotLang != LangRU {
			t.Errorf("ShouldSwitch(%q, EN) = (%v, %v), want (RU, true)", tc.in, gotLang, gotSwitch)
			continue
		}
		if out := wordToString(keys, gotLang); out != tc.wantOut {
			t.Errorf("wordToString(%q, RU) = %q, want %q", tc.in, out, tc.wantOut)
		}
	}

	// Non-dates / invalid dates must NOT switch
	for _, nonDate := range []string{"32/12/2026", "24/13/2026", "12/24/2026", "10/20", "1/2/3", "24.12.2026"} {
		keys := strToKeyPresses(nonDate, LangEN)
		if _, gotSwitch := det.ShouldSwitch(keys, LangEN); gotSwitch {
			t.Errorf("ShouldSwitch(%q, EN) = true, want false", nonDate)
		}
	}

	// Numpad keys: typing 24/12/2026 on Numpad produces valid KeyPresses and switches to 24.12.2026
	numpadVKs := []uint32{0x62, 0x64, 0x6F, 0x61, 0x62, 0x6F, 0x62, 0x60, 0x62, 0x66}
	var numpadKeys []KeyPress
	for _, vk := range numpadVKs {
		kp, ok := mapKey(vk, false, false)
		if !ok {
			t.Fatalf("mapKey(0x%X) failed", vk)
		}
		numpadKeys = append(numpadKeys, kp)
	}
	if gotLang, gotSwitch := det.ShouldSwitch(numpadKeys, LangEN); !gotSwitch || gotLang != LangRU || wordToString(numpadKeys, gotLang) != "24.12.2026" {
		t.Errorf("Numpad 24/12/2026: got (%v, %v, %q), want (RU, true, 24.12.2026)", gotLang, gotSwitch, wordToString(numpadKeys, gotLang))
	}

	// RU layout autocorrect: 24/12/2026 -> 24.12.2026
	ruDateKeys := strToKeyPresses("24/12/2026", LangRU)
	if got, ok := ac.Correct(ruDateKeys, LangRU); !ok || got != "24.12.2026" {
		t.Errorf("AutoCorrect(24/12/2026, RU) = (%q, %v), want (24.12.2026, true)", got, ok)
	}

	// Shift+Pause selection conversion
	if out, lang := ConvertStringLayout("24/12/2026"); out != "24.12.2026" || lang != LangRU {
		t.Errorf("ConvertStringLayout('24/12/2026') = (%q, %v), want ('24.12.2026', RU)", out, lang)
	}
	if out, lang := ConvertStringLayout("24.12.2026"); out != "24/12/2026" || lang != LangEN {
		t.Errorf("ConvertStringLayout('24.12.2026') = (%q, %v), want ('24/12/2026', EN)", out, lang)
	}
}
