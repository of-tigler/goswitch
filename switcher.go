package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Enabled          bool     `json:"enabled"`
	ExcludedPrograms []string `json:"excluded_programs"`
	IgnoredWords     []string `json:"ignored_words"`
}

func getConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(exe), "config.json")
}

func loadConfig() Config {
	cfg := Config{
		Enabled: true,
		ExcludedPrograms: []string{
			"mstsc.exe",
		},
		IgnoredWords: []string{},
	}
	p := getConfigPath()
	data, err := os.ReadFile(p)
	if err != nil {
		if b, mErr := json.MarshalIndent(cfg, "", "  "); mErr == nil {
			_ = os.WriteFile(p, b, 0644)
		}
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg
}

func saveConfig(cfg Config) {
	p := getConfigPath()
	if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0644)
	}
}

type replaceTask struct {
	hwnd        uintptr
	eraseCount  int
	targetLang  Lang
	text        string
	trailingVK  uint16 // e.g., VK_SPACE, VK_RETURN, VK_TAB, or 0
}

type Switcher struct {
	mu           sync.Mutex
	detector     *Detector
	cfg          Config
	enabled      atomic.Bool
	buffer       []KeyPress
	lastHWND     uintptr
	lastWord     []KeyPress
	lastWordLang Lang
	lastSwitched bool
	ignoredWords map[string]bool
	excludedSet  map[string]bool
	tasks        chan replaceTask
}

func NewSwitcher(det *Detector, cfg Config) *Switcher {
	excl := make(map[string]bool, len(cfg.ExcludedPrograms))
	for _, p := range cfg.ExcludedPrograms {
		excl[p] = true
	}
	ign := make(map[string]bool, len(cfg.IgnoredWords))
	for _, w := range cfg.IgnoredWords {
		ign[w] = true
	}
	s := &Switcher{
		detector:     det,
		cfg:          cfg,
		ignoredWords: ign,
		excludedSet:  excl,
		tasks:        make(chan replaceTask, 16),
	}
	s.enabled.Store(cfg.Enabled)
	go s.worker()
	return s
}

func (s *Switcher) IsEnabled() bool {
	return s.enabled.Load()
}

func (s *Switcher) ToggleEnabled() bool {
	next := !s.enabled.Load()
	s.enabled.Store(next)
	s.cfg.Enabled = next
	saveConfig(s.cfg)
	return next
}

func (s *Switcher) worker() {
	for t := range s.tasks {
		sendVK(VK_BACK, t.eraseCount)
		switchWindowLayout(t.hwnd, t.targetLang)
		time.Sleep(15 * time.Millisecond)
		sendUnicodeString(t.text)
		if t.trailingVK != 0 {
			sendVK(t.trailingVK, 1)
		}
	}
}

func (s *Switcher) ClearBuffer() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buffer = s.buffer[:0]
	s.lastSwitched = false
}

// HandleKey returns true if the key event should be swallowed (because we will re-emit it after replacement)
func (s *Switcher) HandleKey(vk uint32) bool {
	if !s.enabled.Load() {
		return false
	}

	// Ignore modifier keys themselves
	switch vk {
	case VK_SHIFT, VK_LSHIFT, VK_RSHIFT,
		VK_CONTROL, VK_LCONTROL, VK_RCONTROL,
		VK_MENU, VK_LMENU, VK_RMENU,
		VK_LWIN, VK_RWIN, VK_CAPITAL:
		return false
	}

	// If Ctrl, Alt, or Win is held down, clear buffer (shortcut)
	ctrl := isKeyDown(VK_CONTROL) || isKeyDown(VK_LCONTROL) || isKeyDown(VK_RCONTROL)
	alt := isKeyDown(VK_MENU) || isKeyDown(VK_LMENU) || isKeyDown(VK_RMENU)
	win := isKeyDown(VK_LWIN) || isKeyDown(VK_RWIN)

	// Ctrl+Z right after auto-switch? Let user undo naturally or clear buffer
	if ctrl || alt || win {
		s.ClearBuffer()
		return false
	}

	hwnd, curLang := getForegroundLang()
	if hwnd == 0 || curLang == LangUnknown {
		s.ClearBuffer()
		return false
	}

	procName := getForegroundProcessName(hwnd)
	if s.excludedSet[procName] {
		s.ClearBuffer()
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if hwnd != s.lastHWND {
		s.buffer = s.buffer[:0]
		s.lastWord = nil
		s.lastSwitched = false
		s.lastHWND = hwnd
	}

	// Pause/Break key: manually convert last word (or current buffer)
	if vk == VK_PAUSE {
		if len(s.buffer) > 0 {
			altLang := LangRU
			if curLang == LangRU {
				altLang = LangEN
			}
			newText := wordToString(s.buffer, altLang)
			n := len(s.buffer)
			s.lastWord = append([]KeyPress(nil), s.buffer...)
			s.lastWordLang = altLang
			s.lastSwitched = true
			s.buffer = s.buffer[:0]
			s.tasks <- replaceTask{
				hwnd:       hwnd,
				eraseCount: n,
				targetLang: altLang,
				text:       newText,
				trailingVK: 0,
			}
			return true
		} else if len(s.lastWord) > 0 {
			// Revert or toggle last word (+1 for the trailing space)
			altLang := LangRU
			if s.lastWordLang == LangRU {
				altLang = LangEN
			}
			if s.lastSwitched {
				// User manually reverted an auto-switched word -> ignore it permanently
				w := wordToString(s.lastWord, s.lastWordLang)
				if !s.ignoredWords[w] {
					s.ignoredWords[w] = true
					s.cfg.IgnoredWords = append(s.cfg.IgnoredWords, w)
					saveConfig(s.cfg)
				}
			}
			newText := wordToString(s.lastWord, altLang)
			n := len(s.lastWord) + 1
			s.lastWordLang = altLang
			s.lastSwitched = false
			s.tasks <- replaceTask{
				hwnd:       hwnd,
				eraseCount: n,
				targetLang: altLang,
				text:       newText,
				trailingVK: VK_SPACE,
			}
			return true
		}
		return false
	}

	// Backspace: pop from buffer
	if vk == VK_BACK {
		if len(s.buffer) > 0 {
			s.buffer = s.buffer[:len(s.buffer)-1]
		}
		return false
	}

	// Word delimiters: Space, Enter, Tab
	if vk == VK_SPACE || vk == VK_RETURN || vk == VK_TAB {
		if len(s.buffer) >= 2 {
			curWord := wordToString(s.buffer, curLang)
			if !s.ignoredWords[curWord] {
				if targetLang, ok := s.detector.ShouldSwitch(s.buffer, curLang); ok {
					newText := wordToString(s.buffer, targetLang)
					n := len(s.buffer)
					s.lastWord = append([]KeyPress(nil), s.buffer...)
					s.lastWordLang = targetLang
					s.lastSwitched = true
					s.buffer = s.buffer[:0]
					s.tasks <- replaceTask{
						hwnd:       hwnd,
						eraseCount: n,
						targetLang: targetLang,
						text:       newText,
						trailingVK: uint16(vk),
					}
					return true
				}
			}
		}
		s.lastWord = append([]KeyPress(nil), s.buffer...)
		s.lastWordLang = curLang
		s.lastSwitched = false
		s.buffer = s.buffer[:0]
		return false
	}

	// Other non-word keys (arrows, Esc, etc.) -> clear buffer
	shift := isKeyDown(VK_SHIFT) || isKeyDown(VK_LSHIFT) || isKeyDown(VK_RSHIFT)
	caps := isCapsLockOn()
	kp, ok := mapKey(vk, shift, caps)
	if !ok {
		s.buffer = s.buffer[:0]
		s.lastSwitched = false
		return false
	}

	if len(s.buffer) < 64 {
		s.buffer = append(s.buffer, kp)
	}
	return false
}
