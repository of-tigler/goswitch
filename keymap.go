package main

import (
	"strings"
	"unicode"
)

type Lang int

const (
	LangUnknown Lang = 0
	LangEN      Lang = 0x0409
	LangRU      Lang = 0x0419
)

type KeyPress struct {
	VK       uint32
	Shift    bool
	Caps     bool
	EN       rune
	RU       rune
	IsLetter bool
}

type keyMapping struct {
	en       rune
	enShift  rune
	ru       rune
	ruShift  rune
	enLetter bool
	ruLetter bool
}

var keyTable = map[uint32]keyMapping{
	// Letters A-Z
	0x41: {'a', 'A', 'ф', 'Ф', true, true}, // A
	0x42: {'b', 'B', 'и', 'И', true, true}, // B
	0x43: {'c', 'C', 'с', 'С', true, true}, // C
	0x44: {'d', 'D', 'в', 'В', true, true}, // D
	0x45: {'e', 'E', 'у', 'У', true, true}, // E
	0x46: {'f', 'F', 'а', 'А', true, true}, // F
	0x47: {'g', 'G', 'п', 'П', true, true}, // G
	0x48: {'h', 'H', 'р', 'Р', true, true}, // H
	0x49: {'i', 'I', 'ш', 'Ш', true, true}, // I
	0x4A: {'j', 'J', 'о', 'О', true, true}, // J
	0x4B: {'k', 'K', 'л', 'Л', true, true}, // K
	0x4C: {'l', 'L', 'д', 'Д', true, true}, // L
	0x4D: {'m', 'M', 'ь', 'Ь', true, true}, // M
	0x4E: {'n', 'N', 'т', 'Т', true, true}, // N
	0x4F: {'o', 'O', 'щ', 'Щ', true, true}, // O
	0x50: {'p', 'P', 'з', 'З', true, true}, // P
	0x51: {'q', 'Q', 'й', 'Й', true, true}, // Q
	0x52: {'r', 'R', 'к', 'К', true, true}, // R
	0x53: {'s', 'S', 'ы', 'Ы', true, true}, // S
	0x54: {'t', 'T', 'е', 'Е', true, true}, // T
	0x55: {'u', 'U', 'г', 'Г', true, true}, // U
	0x56: {'v', 'V', 'м', 'М', true, true}, // V
	0x57: {'w', 'W', 'ц', 'Ц', true, true}, // W
	0x58: {'x', 'X', 'ч', 'Ч', true, true}, // X
	0x59: {'y', 'Y', 'н', 'Н', true, true}, // Y
	0x5A: {'z', 'Z', 'я', 'Я', true, true}, // Z

	// OEM keys that produce Russian letters
	0xBA: {';', ':', 'ж', 'Ж', false, true},  // VK_OEM_1
	0xBC: {',', '<', 'б', 'Б', false, true},  // VK_OEM_COMMA
	0xBE: {'.', '>', 'ю', 'Ю', false, true},  // VK_OEM_PERIOD
	0xC0: {'`', '~', 'ё', 'Ё', false, true},  // VK_OEM_3
	0xDB: {'[', '{', 'х', 'Х', false, true},  // VK_OEM_4
	0xDD: {']', '}', 'ъ', 'Ъ', false, true},  // VK_OEM_6
	0xDE: {'\'', '"', 'э', 'Э', false, true}, // VK_OEM_7

	// Number row (0-9) and shifted symbols that differ between EN and RU
	0x30: {'0', ')', '0', ')', false, false}, // 0
	0x31: {'1', '!', '1', '!', false, false}, // 1
	0x32: {'2', '@', '2', '"', false, false}, // 2
	0x33: {'3', '#', '3', '№', false, false}, // 3
	0x34: {'4', '$', '4', ';', false, false}, // 4
	0x35: {'5', '%', '5', '%', false, false}, // 5
	0x36: {'6', '^', '6', ':', false, false}, // 6
	0x37: {'7', '&', '7', '?', false, false}, // 7
	0x38: {'8', '*', '8', '*', false, false}, // 8
	0x39: {'9', '(', '9', '(', false, false}, // 9

	// Other punctuation keys
	0xBB: {'=', '+', '=', '+', false, false},  // VK_OEM_PLUS
	0xBD: {'-', '_', '-', '_', false, false},  // VK_OEM_MINUS
	0xBF: {'/', '?', '.', ',', false, false},  // VK_OEM_2
	0xDC: {'\\', '|', '\\', '/', false, false}, // VK_OEM_5

	// Numpad keys (so dates/numbers typed on Numpad work with Pause/Break & auto-conversion)
	0x60: {'0', '0', '0', '0', false, false}, // VK_NUMPAD0
	0x61: {'1', '1', '1', '1', false, false}, // VK_NUMPAD1
	0x62: {'2', '2', '2', '2', false, false}, // VK_NUMPAD2
	0x63: {'3', '3', '3', '3', false, false}, // VK_NUMPAD3
	0x64: {'4', '4', '4', '4', false, false}, // VK_NUMPAD4
	0x65: {'5', '5', '5', '5', false, false}, // VK_NUMPAD5
	0x66: {'6', '6', '6', '6', false, false}, // VK_NUMPAD6
	0x67: {'7', '7', '7', '7', false, false}, // VK_NUMPAD7
	0x68: {'8', '8', '8', '8', false, false}, // VK_NUMPAD8
	0x69: {'9', '9', '9', '9', false, false}, // VK_NUMPAD9
	0x6E: {'.', '.', ',', ',', false, false}, // VK_DECIMAL
	0x6F: {'/', '/', '.', '.', false, false}, // VK_DIVIDE
}

func mapKey(vk uint32, shift, caps bool) (KeyPress, bool) {
	m, ok := keyTable[vk]
	if !ok {
		return KeyPress{}, false
	}

	var enRune, ruRune rune
	if m.enLetter {
		if shift != caps {
			enRune = m.enShift
		} else {
			enRune = m.en
		}
	} else {
		if shift {
			enRune = m.enShift
		} else {
			enRune = m.en
		}
	}

	if m.ruLetter {
		if shift != caps {
			ruRune = m.ruShift
		} else {
			ruRune = m.ru
		}
	} else {
		if shift {
			ruRune = m.ruShift
		} else {
			ruRune = m.ru
		}
	}

	return KeyPress{
		VK:       vk,
		Shift:    shift,
		Caps:     caps,
		EN:       enRune,
		RU:       ruRune,
		IsLetter: m.enLetter || m.ruLetter,
	}, true
}

func wordToString(keys []KeyPress, lang Lang) string {
	buf := make([]rune, len(keys))
	for i, k := range keys {
		if lang == LangRU {
			buf[i] = k.RU
		} else {
			buf[i] = k.EN
		}
	}
	return string(buf)
}

var (
	enToRuRune map[rune]rune
	ruToEnRune map[rune]rune
)

func init() {
	enToRuRune = make(map[rune]rune, len(keyTable)*2)
	ruToEnRune = make(map[rune]rune, len(keyTable)*2)

	// Priority 1: Letters A-Z and OEM keys that map to Russian letters
	for vk := uint32(0x41); vk <= 0x5A; vk++ {
		m := keyTable[vk]
		enToRuRune[m.en] = m.ru
		enToRuRune[m.enShift] = m.ruShift
		ruToEnRune[m.ru] = m.en
		ruToEnRune[m.ruShift] = m.enShift
	}
	for _, vk := range []uint32{0xBA, 0xBC, 0xBE, 0xC0, 0xDB, 0xDD, 0xDE} {
		m := keyTable[vk]
		enToRuRune[m.en] = m.ru
		enToRuRune[m.enShift] = m.ruShift
		ruToEnRune[m.ru] = m.en
		ruToEnRune[m.ruShift] = m.enShift
	}
	// Priority 2: Punctuation / number-row shifted symbols (only if not already mapped)
	for _, vk := range []uint32{0xBF, 0x32, 0x33, 0x34, 0x36, 0x37, 0xDC} {
		m := keyTable[vk]
		if m.en != m.ru {
			if _, exists := enToRuRune[m.en]; !exists {
				enToRuRune[m.en] = m.ru
			}
			if _, exists := ruToEnRune[m.ru]; !exists {
				ruToEnRune[m.ru] = m.en
			}
		}
		if m.enShift != m.ruShift {
			if _, exists := enToRuRune[m.enShift]; !exists {
				enToRuRune[m.enShift] = m.ruShift
			}
			if _, exists := ruToEnRune[m.ruShift]; !exists {
				ruToEnRune[m.ruShift] = m.enShift
			}
		}
	}
}

// ConvertStringLayout converts an arbitrary selected string between EN and RU layouts
// by auto-detecting which script is dominant in the input.
func ConvertStringLayout(s string) (string, Lang) {
	latCount := 0
	cyrCount := 0
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			latCount++
		} else if (r >= 'а' && r <= 'я') || (r >= 'А' && r <= 'Я') || r == 'ё' || r == 'Ё' {
			cyrCount++
		}
	}

	if latCount == 0 && cyrCount == 0 {
		trimmed := strings.TrimSpace(s)
		if isDotDate(trimmed) {
			return strings.ReplaceAll(s, ".", "/"), LangEN
		}
		if isSlashDate(trimmed) {
			return strings.ReplaceAll(s, "/", "."), LangRU
		}
	}

	targetLang := LangRU
	table := enToRuRune
	if cyrCount > latCount {
		targetLang = LangEN
		table = ruToEnRune
	}

	var out []rune
	for _, r := range s {
		if mapped, ok := table[r]; ok {
			out = append(out, mapped)
		} else {
			out = append(out, r)
		}
	}
	return string(out), targetLang
}

// ToggleStringCase cycles text case: lowercase -> UPPERCASE -> Sentence case -> lowercase.
func ToggleStringCase(s string) string {
	hasLetter := false
	allLower := true
	allUpper := true
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.IsLower(r) {
				allLower = false
			}
			if !unicode.IsUpper(r) {
				allUpper = false
			}
		}
	}
	if !hasLetter {
		return s
	}
	if allLower {
		return strings.ToUpper(s)
	}
	if allUpper {
		return toSentenceCase(s)
	}
	return strings.ToLower(s)
}

func toSentenceCase(s string) string {
	runes := []rune(strings.ToLower(s))
	capNext := true
	for i, r := range runes {
		if unicode.IsLetter(r) {
			if capNext {
				runes[i] = unicode.ToUpper(r)
				capNext = false
			}
		} else if r == '.' || r == '!' || r == '?' || r == '\n' {
			capNext = true
		}
	}
	return string(runes)
}
