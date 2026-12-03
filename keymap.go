package main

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
