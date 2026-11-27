package main

import (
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
