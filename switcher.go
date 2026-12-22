package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Enabled           bool     `json:"enabled"`
	LiveSwitch        bool     `json:"live_switch"`
	AutoCorrect       bool     `json:"auto_correct"`
	AutoCapitalize    bool     `json:"auto_capitalize"`
	SoundFeedback     bool     `json:"sound_feedback"`
	PauseInFullscreen bool     `json:"pause_in_fullscreen"`
	AutoUpdate        bool     `json:"auto_update"`
	BetaChannel       bool     `json:"beta_channel"`
	UpdateURL         string   `json:"update_url,omitempty"`
	UpdateToken       string   `json:"update_token,omitempty"`
	ExcludedPrograms  []string `json:"excluded_programs"`
	IgnoredWords      []string `json:"ignored_words"`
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
		Enabled:           true,
		LiveSwitch:        true,
		AutoCorrect:       true,
		AutoCapitalize:    true,
		SoundFeedback:     false,
		PauseInFullscreen: true,
		AutoUpdate:        true,
		BetaChannel:       isPrereleaseVersion(AppVersion),
		UpdateURL:         DefaultUpdateURL,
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
	if strings.TrimSpace(cfg.UpdateURL) == "" {
		cfg.UpdateURL = DefaultUpdateURL
	}
	return cfg
}

func saveConfig(cfg Config) {
	p := getConfigPath()
	if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0644)
	}
}

type replaceTask struct {
	hwnd                uintptr
	eraseCount          int
	targetLang          Lang
	switchLayout        bool
	convertSelection    bool
	toggleCaseSelection bool
	text                string
	trailingVK          uint16 // e.g., VK_SPACE, VK_RETURN, VK_TAB, or 0
	countStat           bool
	countCorrect        bool
}

type Switcher struct {
	mu                sync.Mutex
	detector          *Detector
	corrector         *AutoCorrector
	cfg               Config
	enabled           atomic.Bool
	liveSwitch        atomic.Bool
	autoCorrect       atomic.Bool
	autoCapitalize    atomic.Bool
	soundFeedback     atomic.Bool
	pauseInFullscreen atomic.Bool
	switchCount       atomic.Int64
	correctCount      atomic.Int64
	onSwitch          func()
	buffer            []KeyPress
	lastHWND          uintptr
	lastWord          []KeyPress
	lastWordLang      Lang
	lastSwitched      bool
	lastTrailingVK    uint16
	lastAutoCorrected bool
	lastOrigText      string
	lastFixedText     string
	expectSentenceCap bool
	ignoredWords      map[string]bool
	excludedSet       map[string]bool
	tasks             chan replaceTask
}

func NewSwitcher(det *Detector, ac *AutoCorrector, cfg Config) *Switcher {
	s := &Switcher{
		detector:  det,
		corrector: ac,
		tasks:     make(chan replaceTask, 16),
	}
	s.applyConfigLocked(cfg)
	go s.worker()
	return s
}

func (s *Switcher) applyConfigLocked(cfg Config) {
	excl := make(map[string]bool, len(cfg.ExcludedPrograms))
	normalizedExcl := make([]string, 0, len(cfg.ExcludedPrograms))
	for _, p := range cfg.ExcludedPrograms {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" && !excl[p] {
			excl[p] = true
			normalizedExcl = append(normalizedExcl, p)
		}
	}
	cfg.ExcludedPrograms = normalizedExcl

	ign := make(map[string]bool, len(cfg.IgnoredWords))
	normalizedIgn := make([]string, 0, len(cfg.IgnoredWords))
	for _, w := range cfg.IgnoredWords {
		w = strings.TrimSpace(w)
		if w != "" && !ign[w] {
			ign[w] = true
			normalizedIgn = append(normalizedIgn, w)
		}
	}
	cfg.IgnoredWords = normalizedIgn

	s.cfg = cfg
	s.excludedSet = excl
	s.ignoredWords = ign
	s.enabled.Store(cfg.Enabled)
	s.liveSwitch.Store(cfg.LiveSwitch)
	s.autoCorrect.Store(cfg.AutoCorrect)
	s.autoCapitalize.Store(cfg.AutoCapitalize)
	s.soundFeedback.Store(cfg.SoundFeedback)
	s.pauseInFullscreen.Store(cfg.PauseInFullscreen)
}

func (s *Switcher) GetConfig() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.cfg
	cp.ExcludedPrograms = append([]string(nil), s.cfg.ExcludedPrograms...)
	cp.IgnoredWords = append([]string(nil), s.cfg.IgnoredWords...)
	return cp
}

func (s *Switcher) UpdateConfig(cfg Config) {
	s.mu.Lock()
	s.applyConfigLocked(cfg)
	saveConfig(s.cfg)
	s.mu.Unlock()
}

func (s *Switcher) SwitchCount() int64 {
	return s.switchCount.Load()
}

func (s *Switcher) CorrectCount() int64 {
	return s.correctCount.Load()
}

func (s *Switcher) IsEnabled() bool {
	return s.enabled.Load()
}

func (s *Switcher) IsAutoCorrectEnabled() bool {
	return s.autoCorrect.Load()
}

func (s *Switcher) ToggleEnabled() bool {
	s.mu.Lock()
	next := !s.enabled.Load()
	s.enabled.Store(next)
	s.cfg.Enabled = next
	saveConfig(s.cfg)
	s.mu.Unlock()
	return next
}

func (s *Switcher) ToggleAutoCorrect() bool {
	s.mu.Lock()
	next := !s.autoCorrect.Load()
	s.autoCorrect.Store(next)
	s.cfg.AutoCorrect = next
	saveConfig(s.cfg)
	s.mu.Unlock()
	return next
}

func (s *Switcher) ReloadDictionaries() {
	if s.detector != nil {
		_ = s.detector.ReloadUserDict(getUserDictPath())
	}
	if s.corrector != nil {
		_ = s.corrector.ReloadUserRules(getAutoCorrectPath())
	}
}

func (s *Switcher) worker() {
	for t := range s.tasks {
		if t.convertSelection || t.toggleCaseSelection {
			prevClip, hadPrev := getClipboardText()
			const sentinel = "\x00__GS_EMPTY__\x00"
			setClipboardText(sentinel)
			sendCtrlKey('C')
			time.Sleep(60 * time.Millisecond)

			selected, ok := getClipboardText()
			if ok && selected != "" && selected != sentinel {
				var converted string
				var targetLang Lang
				if t.convertSelection {
					converted, targetLang = ConvertStringLayout(selected)
				} else {
					converted = ToggleStringCase(selected)
				}
				if converted != selected {
					setClipboardText(converted)
					if t.convertSelection && targetLang != LangUnknown {
						switchWindowLayout(t.hwnd, targetLang)
						time.Sleep(15 * time.Millisecond)
					}
					sendCtrlKey('V')
					time.Sleep(90 * time.Millisecond)
					if t.countStat {
						s.switchCount.Add(1)
						if s.soundFeedback.Load() {
							playFeedbackSound(true)
						}
						if s.onSwitch != nil {
							s.onSwitch()
						}
					}
					if t.countCorrect {
						s.correctCount.Add(1)
						if s.soundFeedback.Load() {
							playFeedbackSound(false)
						}
						if s.onSwitch != nil {
							s.onSwitch()
						}
					}
				}
			}
			if hadPrev {
				setClipboardText(prevClip)
			}
			continue
		}

		replaced := false
		focusHwnd := getFocusedControl(t.hwnd)
		if isSmartEditControl(focusHwnd) {
			if t.trailingVK == VK_SPACE {
				if replaceTextDirect(focusHwnd, t.eraseCount, t.text+" ") {
					if t.switchLayout {
						switchWindowLayout(t.hwnd, t.targetLang)
					}
					replaced = true
				}
			} else if replaceTextDirect(focusHwnd, t.eraseCount, t.text) {
				if t.switchLayout {
					switchWindowLayout(t.hwnd, t.targetLang)
				}
				if t.trailingVK != 0 {
					sendVK(t.trailingVK, 1)
				}
				replaced = true
			}
		}

		if !replaced {
			sendVK(VK_BACK, t.eraseCount)
			if t.switchLayout {
				switchWindowLayout(t.hwnd, t.targetLang)
				time.Sleep(15 * time.Millisecond)
			}
			sendUnicodeString(t.text)
			if t.trailingVK != 0 {
				sendVK(t.trailingVK, 1)
			}
		}

		if t.countStat {
			s.switchCount.Add(1)
			if s.soundFeedback.Load() {
				playFeedbackSound(true)
			}
			if s.onSwitch != nil {
				s.onSwitch()
			}
		}
		if t.countCorrect {
			s.correctCount.Add(1)
			if s.soundFeedback.Load() {
				playFeedbackSound(false)
			}
			if s.onSwitch != nil {
				s.onSwitch()
			}
		}
	}
}

func (s *Switcher) ClearBuffer() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buffer = s.buffer[:0]
	s.lastSwitched = false
	s.lastAutoCorrected = false
	s.expectSentenceCap = false
}

func (s *Switcher) addIgnoredWordLocked(w string) {
	w = strings.TrimSpace(w)
	if w == "" || s.ignoredWords[w] {
		return
	}
	s.ignoredWords[w] = true
	s.cfg.IgnoredWords = append(s.cfg.IgnoredWords, w)
	saveConfig(s.cfg)
}

func (s *Switcher) isIgnoredLocked(word string) bool {
	if s.ignoredWords[word] {
		return true
	}
	return s.ignoredWords[strings.ToLower(word)]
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

	ctrl := isKeyDown(VK_CONTROL) || isKeyDown(VK_LCONTROL) || isKeyDown(VK_RCONTROL)
	alt := isKeyDown(VK_MENU) || isKeyDown(VK_LMENU) || isKeyDown(VK_RMENU)
	win := isKeyDown(VK_LWIN) || isKeyDown(VK_RWIN)

	// Alt + Pause/Break: cycle case of selected text (lower -> UPPER -> Sentence)
	if vk == VK_PAUSE && alt && !ctrl && !win {
		hwnd, _ := getForegroundLang()
		if hwnd != 0 {
			procName := getForegroundProcessName(hwnd)
			if !s.excludedSet[procName] && !(s.pauseInFullscreen.Load() && isFullscreenWindow(hwnd)) {
				s.ClearBuffer()
				s.tasks <- replaceTask{
					hwnd:                hwnd,
					toggleCaseSelection: true,
					countCorrect:        true,
				}
				return true
			}
		}
		return false
	}

	// If Ctrl, Alt, or Win is held down, clear buffer (shortcut)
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

	if s.pauseInFullscreen.Load() && isFullscreenWindow(hwnd) {
		s.ClearBuffer()
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if hwnd != s.lastHWND {
		s.buffer = s.buffer[:0]
		s.lastWord = nil
		s.lastSwitched = false
		s.lastAutoCorrected = false
		s.lastTrailingVK = 0
		s.expectSentenceCap = false
		s.lastHWND = hwnd
	}

	// Pause/Break key:
	// - Shift + Pause/Break: convert selected text (entire phrase/sentence) via clipboard
	// - Pause/Break: manually convert last word (or current buffer), or revert auto-switch / autocorrect
	if vk == VK_PAUSE {
		if isKeyDown(VK_SHIFT) || isKeyDown(VK_LSHIFT) || isKeyDown(VK_RSHIFT) {
			s.buffer = s.buffer[:0]
			s.lastSwitched = false
			s.lastAutoCorrected = false
			s.expectSentenceCap = false
			s.tasks <- replaceTask{
				hwnd:             hwnd,
				convertSelection: true,
				countStat:        true,
			}
			return true
		}
		if len(s.buffer) > 0 {
			altLang := LangRU
			if curLang == LangRU {
				altLang = LangEN
			}
			newText := wordToString(s.buffer, altLang)
			n := len(s.buffer)
			s.lastWord = append([]KeyPress(nil), s.buffer...)
			s.lastWordLang = altLang
			s.lastSwitched = false
			s.lastAutoCorrected = false
			s.lastTrailingVK = 0
			s.buffer = s.buffer[:0]
			s.tasks <- replaceTask{
				hwnd:         hwnd,
				eraseCount:   n,
				targetLang:   altLang,
				switchLayout: true,
				text:         newText,
				trailingVK:   0,
				countStat:    true,
			}
			return true
		} else if s.lastAutoCorrected && s.lastOrigText != "" {
			// Revert autocorrection and ignore original word permanently
			s.addIgnoredWordLocked(s.lastOrigText)
			eraseCount := len([]rune(s.lastFixedText))
			trailing := s.lastTrailingVK
			if trailing != 0 {
				eraseCount++
			}
			origText := s.lastOrigText
			s.lastAutoCorrected = false
			s.tasks <- replaceTask{
				hwnd:         hwnd,
				eraseCount:   eraseCount,
				targetLang:   s.lastWordLang,
				switchLayout: false,
				text:         origText,
				trailingVK:   trailing,
			}
			return true
		} else if len(s.lastWord) > 0 {
			// Revert or toggle last word
			altLang := LangRU
			if s.lastWordLang == LangRU {
				altLang = LangEN
			}
			if s.lastSwitched {
				// User manually reverted an auto-switched word -> ignore the ORIGINAL word permanently
				origWord := wordToString(s.lastWord, altLang)
				s.addIgnoredWordLocked(origWord)
			}
			newText := wordToString(s.lastWord, altLang)
			n := len(s.lastWord)
			trailing := s.lastTrailingVK
			if trailing != 0 {
				n++
			}
			s.lastWordLang = altLang
			s.lastSwitched = false
			s.tasks <- replaceTask{
				hwnd:         hwnd,
				eraseCount:   n,
				targetLang:   altLang,
				switchLayout: true,
				text:         newText,
				trailingVK:   trailing,
			}
			return true
		}
		return false
	}

	// Backspace: pop from buffer
	if vk == VK_BACK {
		if len(s.buffer) > 0 {
			s.buffer = s.buffer[:len(s.buffer)-1]
		} else {
			s.expectSentenceCap = false
		}
		return false
	}

	// Word delimiters: Space, Enter, Tab
	if vk == VK_SPACE || vk == VK_RETURN || vk == VK_TAB {
		wantCap := s.autoCapitalize.Load() && s.expectSentenceCap
		s.expectSentenceCap = false

		if len(s.buffer) >= 1 {
			curWord := wordToString(s.buffer, curLang)
			ignored := s.isIgnoredLocked(curWord)

			if !ignored && len(s.buffer) >= 2 {
				// 0. Priority: explicit user snippets / built-in snippets (e.g. ";date", ";mail")
				if s.autoCorrect.Load() && s.corrector != nil && s.corrector.HasSnippetOrUserRule(curWord) {
					if fixedText, ok := s.corrector.Correct(s.buffer, curLang); ok && fixedText != curWord {
						n := len(s.buffer)
						s.lastWord = append([]KeyPress(nil), s.buffer...)
						s.lastWordLang = curLang
						s.lastSwitched = false
						s.lastAutoCorrected = true
						s.lastOrigText = curWord
						s.lastFixedText = fixedText
						s.lastTrailingVK = uint16(vk)
						s.buffer = s.buffer[:0]
						if vk == VK_SPACE && shouldExpectSentenceCap(fixedText) {
							s.expectSentenceCap = true
						}
						s.tasks <- replaceTask{
							hwnd:         hwnd,
							eraseCount:   n,
							targetLang:   curLang,
							switchLayout: false,
							text:         fixedText,
							trailingVK:   uint16(vk),
							countCorrect: true,
						}
						return true
					}
				}

				// 1. Check layout switch
				if targetLang, ok := s.detector.ShouldSwitch(s.buffer, curLang); ok {
					newText := wordToString(s.buffer, targetLang)
					if wantCap {
						if capText, ok := capitalizeFirstRune(newText); ok {
							newText = capText
						}
					}
					n := len(s.buffer)
					s.lastWord = append([]KeyPress(nil), s.buffer...)
					s.lastWordLang = targetLang
					s.lastSwitched = true
					s.lastAutoCorrected = false
					s.lastTrailingVK = uint16(vk)
					s.buffer = s.buffer[:0]
					if vk == VK_SPACE && shouldExpectSentenceCap(newText) {
						s.expectSentenceCap = true
					}
					s.tasks <- replaceTask{
						hwnd:         hwnd,
						eraseCount:   n,
						targetLang:   targetLang,
						switchLayout: true,
						text:         newText,
						trailingVK:   uint16(vk),
						countStat:    true,
					}
					return true
				}

				// 2. Check typo / case / hyphen autocorrection (within current layout)
				if s.autoCorrect.Load() && s.corrector != nil && len(s.buffer) >= 3 {
					if fixedText, ok := s.corrector.Correct(s.buffer, curLang); ok && fixedText != curWord {
						if wantCap {
							if capText, ok := capitalizeFirstRune(fixedText); ok {
								fixedText = capText
							}
						}
						n := len(s.buffer)
						s.lastWord = append([]KeyPress(nil), s.buffer...)
						s.lastWordLang = curLang
						s.lastSwitched = false
						s.lastAutoCorrected = true
						s.lastOrigText = curWord
						s.lastFixedText = fixedText
						s.lastTrailingVK = uint16(vk)
						s.buffer = s.buffer[:0]
						if vk == VK_SPACE && shouldExpectSentenceCap(fixedText) {
							s.expectSentenceCap = true
						}
						s.tasks <- replaceTask{
							hwnd:         hwnd,
							eraseCount:   n,
							targetLang:   curLang,
							switchLayout: false,
							text:         fixedText,
							trailingVK:   uint16(vk),
							countCorrect: true,
						}
						return true
					}
				}
			}

			// 3. Auto-capitalize first word of a new sentence (after . ! ?)
			if wantCap && !ignored {
				if capText, ok := capitalizeFirstRune(curWord); ok && capText != curWord {
					n := len(s.buffer)
					s.lastWord = append([]KeyPress(nil), s.buffer...)
					s.lastWordLang = curLang
					s.lastSwitched = false
					s.lastAutoCorrected = true
					s.lastOrigText = curWord
					s.lastFixedText = capText
					s.lastTrailingVK = uint16(vk)
					s.buffer = s.buffer[:0]
					if vk == VK_SPACE && shouldExpectSentenceCap(capText) {
						s.expectSentenceCap = true
					}
					s.tasks <- replaceTask{
						hwnd:         hwnd,
						eraseCount:   n,
						targetLang:   curLang,
						switchLayout: false,
						text:         capText,
						trailingVK:   uint16(vk),
						countCorrect: true,
					}
					return true
				}
			}

			if vk == VK_SPACE && shouldExpectSentenceCap(curWord) {
				s.expectSentenceCap = true
			}
		}

		s.lastWord = append([]KeyPress(nil), s.buffer...)
		s.lastWordLang = curLang
		s.lastSwitched = false
		s.lastAutoCorrected = false
		s.lastTrailingVK = uint16(vk)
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
		s.lastAutoCorrected = false
		s.expectSentenceCap = false
		return false
	}

	if len(s.buffer) < 64 {
		s.buffer = append(s.buffer, kp)
	}

	if s.liveSwitch.Load() && len(s.buffer) >= 4 {
		curWord := wordToString(s.buffer, curLang)
		if !s.isIgnoredLocked(curWord) && !(s.corrector != nil && s.corrector.HasSnippetOrUserRule(curWord)) {
			if targetLang, ok := s.detector.ShouldSwitchLive(s.buffer, curLang); ok {
				newText := wordToString(s.buffer, targetLang)
				if s.autoCapitalize.Load() && s.expectSentenceCap {
					if capText, ok := capitalizeFirstRune(newText); ok {
						newText = capText
					}
					s.expectSentenceCap = false
				}
				eraseCount := len(s.buffer) - 1 // current key is swallowed
				s.lastWord = append([]KeyPress(nil), s.buffer...)
				s.lastWordLang = targetLang
				s.lastSwitched = true
				s.lastAutoCorrected = false
				s.lastTrailingVK = 0
				s.buffer = s.buffer[:0]
				s.tasks <- replaceTask{
					hwnd:         hwnd,
					eraseCount:   eraseCount,
					targetLang:   targetLang,
					switchLayout: true,
					text:         newText,
					trailingVK:   0,
					countStat:    true,
				}
				return true
			}
		}
	}
	return false
}
