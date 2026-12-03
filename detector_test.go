package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func strToKeyPresses(s string, lang Lang) []KeyPress {
	// Build reverse lookup from rune to KeyPress
	var res []KeyPress
	for _, r := range s {
		found := false
		for vk, m := range keyTable {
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
		{"ghbdtn", LangEN, true, LangRU, "привет"},
		{"gjghj,eq", LangEN, true, LangRU, "попробуй"},
		{"cfv", LangEN, true, LangRU, "сам"},
		{"drk.xbnm", LangEN, true, LangRU, "включить"},
		{"dfhbfyn", LangEN, true, LangRU, "вариант"},
		{"hello", LangEN, false, LangEN, "hello"},
		{"git", LangEN, false, LangEN, "git"},
		{"API", LangEN, false, LangEN, "API"},
		{"don't", LangEN, false, LangEN, "don't"},
		{"руддщ", LangRU, true, LangEN, "hello"},
		{"пше", LangRU, true, LangEN, "git"},
		{"привет", LangRU, false, LangRU, "привет"},
		{"попробуй", LangRU, false, LangRU, "попробуй"},
		{"lf", LangEN, true, LangRU, "да"},
		{"yt", LangEN, true, LangRU, "не"},
		{"ok", LangEN, false, LangEN, "ok"},
		{"cd", LangEN, false, LangEN, "cd"},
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

func TestUpdaterSemverAndCheck(t *testing.T) {
	if !isNewerVersion("v1.2.1", "v1.2.0") {
		t.Errorf("expected v1.2.1 > v1.2.0")
	}
	if !isNewerVersion("2.0.0", "v1.9.9") {
		t.Errorf("expected 2.0.0 > v1.9.9")
	}
	if isNewerVersion("v1.2.0", "v1.2.0") {
		t.Errorf("expected v1.2.0 == v1.2.0")
	}
	if isNewerVersion("v1.1.0", "v1.2.0") {
		t.Errorf("expected v1.1.0 < v1.2.0")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"tag_name":"v9.9.9","assets":[{"name":"GoSwitch.exe","browser_download_url":"http://example.com/GoSwitch.exe"}]}`)
	}))
	defer srv.Close()

	ver, dl, hasUpd, err := checkForUpdate(srv.URL, "")
	if err != nil {
		t.Fatalf("checkForUpdate failed: %v", err)
	}
	if !hasUpd || ver != "v9.9.9" || dl != "http://example.com/GoSwitch.exe" {
		t.Errorf("unexpected result: ver=%q dl=%q hasUpd=%v", ver, dl, hasUpd)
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
		{"ghbd", LangEN, true, LangRU},     // прив (prefix of привет)
		{"drk.", LangEN, true, LangRU},     // вклю (OEM dot)
		{"рудд", LangRU, true, LangEN},     // hell (prefix of hello)
		{"kub", LangEN, false, LangEN},     // valid EN prefix (kubernetes)
		{"don'", LangEN, false, LangEN},    // contraction in progress
		{"http", LangEN, false, LangEN},    // tech prefix
		{"SQL", LangEN, false, LangEN},     // all-caps abbreviation
		{"hello", LangEN, false, LangEN},   // valid EN word
		{"привет", LangRU, false, LangRU},  // valid RU word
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
