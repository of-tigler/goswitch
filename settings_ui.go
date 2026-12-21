package main

import (
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	idChkEnabled     = 2001
	idChkLiveSwitch  = 2002
	idChkAutoCorrect = 2003
	idChkAutostart   = 2004
	idChkFullscreen  = 2005
	idChkAutoUpdate  = 2006
	idChkBetaChannel = 2007
	idEditExcluded   = 2008
	idEditIgnored    = 2009
	idBtnSave        = 2010
	idBtnCancel      = 2011
	idBtnUserDict    = 2012
	idBtnAutoCorrect = 2013
)

var (
	settingsOnce        sync.Once
	settingsHWND        uintptr
	ctrlChkEnabled      uintptr
	ctrlChkLiveSwitch   uintptr
	ctrlChkAutoCorrect  uintptr
	ctrlChkAutostart    uintptr
	ctrlChkFullscreen   uintptr
	ctrlChkAutoUpdate   uintptr
	ctrlChkBetaChannel  uintptr
	ctrlEditExcluded    uintptr
	ctrlEditIgnored     uintptr
	settingsClassPtr, _ = syscall.UTF16PtrFromString("GoSwitchSettingsClass")
)

func splitLines(s string, splitComma bool) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if splitComma {
		s = strings.ReplaceAll(s, ",", "\n")
	}
	raw := strings.Split(s, "\n")
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func settingsWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_CTLCOLORSTATIC:
		brush, _, _ := procGetSysColorBrush.Call(COLOR_BTNFACE)
		return brush
	case WM_COMMAND:
		id := uint16(wParam & 0xFFFF)
		switch id {
		case idBtnSave:
			enabled := isChecked(ctrlChkEnabled)
			liveSwitch := isChecked(ctrlChkLiveSwitch)
			autoCorrect := isChecked(ctrlChkAutoCorrect)
			autostart := isChecked(ctrlChkAutostart)
			fullscreen := isChecked(ctrlChkFullscreen)
			autoUpdate := isChecked(ctrlChkAutoUpdate)
			betaChannel := isChecked(ctrlChkBetaChannel)
			excluded := splitLines(getWindowText(ctrlEditExcluded), true)
			ignored := splitLines(getWindowText(ctrlEditIgnored), false)

			prev := globalSwitcher.GetConfig()
			cfg := Config{
				Enabled:           enabled,
				LiveSwitch:        liveSwitch,
				AutoCorrect:       autoCorrect,
				PauseInFullscreen: fullscreen,
				AutoUpdate:        autoUpdate,
				BetaChannel:       betaChannel,
				UpdateURL:         prev.UpdateURL,
				UpdateToken:       prev.UpdateToken,
				ExcludedPrograms:  excluded,
				IgnoredWords:      ignored,
			}
			globalSwitcher.UpdateConfig(cfg)
			globalSwitcher.ReloadDictionaries()
			setAutostart(autostart)
			updateTrayIcon(mainHWND)
			procDestroyWindow.Call(hwnd)
			return 0
		case idBtnCancel, 2: // IDCANCEL = 2 (Esc)
			procDestroyWindow.Call(hwnd)
			return 0
		case idBtnUserDict:
			p := getUserDictPath()
			ensureDefaultUserDict(p)
			_ = exec.Command("notepad.exe", p).Start()
			return 0
		case idBtnAutoCorrect:
			p := getAutoCorrectPath()
			ensureDefaultAutoCorrectFile(p)
			_ = exec.Command("notepad.exe", p).Start()
			return 0
		}
	case WM_CLOSE:
		procDestroyWindow.Call(hwnd)
		return 0
	case WM_DESTROY:
		settingsHWND = 0
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func isChecked(hwnd uintptr) bool {
	ret, _, _ := procSendMessageW.Call(hwnd, BM_GETCHECK, 0, 0)
	return ret == BST_CHECKED
}

func setChecked(hwnd uintptr, checked bool) {
	val := uintptr(BST_UNCHECKED)
	if checked {
		val = BST_CHECKED
	}
	procSendMessageW.Call(hwnd, BM_SETCHECK, val, 0)
}

func createChildControl(hInst, parent, font uintptr, class, text string, style, exStyle uintptr, x, y, w, h, id int32) uintptr {
	clsPtr, _ := syscall.UTF16PtrFromString(class)
	txtPtr, _ := syscall.UTF16PtrFromString(text)
	hwnd, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(txtPtr)),
		style|WS_CHILD|WS_VISIBLE,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		parent,
		uintptr(id),
		hInst,
		0,
	)
	if hwnd != 0 && font != 0 {
		procSendMessageW.Call(hwnd, WM_SETFONT, font, 1)
	}
	return hwnd
}

func openSettingsWindow() {
	if settingsHWND != 0 {
		procShowWindow.Call(settingsHWND, SW_RESTORE)
		procSetForegroundWindow.Call(settingsHWND)
		return
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	settingsOnce.Do(func() {
		bgBrush, _, _ := procGetSysColorBrush.Call(COLOR_BTNFACE)
		wc := WNDCLASSEXW{
			CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
			LpfnWndProc:   syscall.NewCallback(settingsWndProc),
			HInstance:     hInst,
			HbrBackground: bgBrush,
			LpszClassName: settingsClassPtr,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	const winW, winH = 448, 582
	scrW, _, _ := procGetSystemMetrics.Call(SM_CXSCREEN)
	scrH, _, _ := procGetSystemMetrics.Call(SM_CYSCREEN)
	posX := (int32(scrW) - winW) / 2
	posY := (int32(scrH) - winH) / 2

	titlePtr, _ := syscall.UTF16PtrFromString("Настройки GoSwitch")
	settingsHWND, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(settingsClassPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		WS_OVERLAPPED|WS_CAPTION|WS_SYSMENU|WS_MINIMIZEBOX|WS_VISIBLE,
		uintptr(posX), uintptr(posY), winW, winH,
		mainHWND,
		0,
		hInst,
		0,
	)
	if settingsHWND == 0 {
		return
	}

	font, _, _ := procGetStockObject.Call(DEFAULT_GUI_FONT)
	cfg := globalSwitcher.GetConfig()

	ctrlChkEnabled = createChildControl(hInst, settingsHWND, font, "BUTTON", "Включить автопереключение раскладки",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 14, 400, 22, idChkEnabled)
	setChecked(ctrlChkEnabled, cfg.Enabled)

	ctrlChkLiveSwitch = createChildControl(hInst, settingsHWND, font, "BUTTON", "Переключать при наборе (как Punto Switcher)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 40, 400, 22, idChkLiveSwitch)
	setChecked(ctrlChkLiveSwitch, cfg.LiveSwitch)

	ctrlChkAutoCorrect = createChildControl(hInst, settingsHWND, font, "BUTTON", "Автоисправление опечаток и регистра (ПРивет → Привет)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 66, 400, 22, idChkAutoCorrect)
	setChecked(ctrlChkAutoCorrect, cfg.AutoCorrect)

	ctrlChkAutostart = createChildControl(hInst, settingsHWND, font, "BUTTON", "Запускать вместе с Windows (автозапуск)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 92, 400, 22, idChkAutostart)
	setChecked(ctrlChkAutostart, isAutostartEnabled())

	ctrlChkFullscreen = createChildControl(hInst, settingsHWND, font, "BUTTON", "Пауза в полноэкранных приложениях и играх (Game Mode)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 118, 400, 22, idChkFullscreen)
	setChecked(ctrlChkFullscreen, cfg.PauseInFullscreen)

	ctrlChkAutoUpdate = createChildControl(hInst, settingsHWND, font, "BUTTON", "Автоматически проверять и устанавливать обновления",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 144, 400, 22, idChkAutoUpdate)
	setChecked(ctrlChkAutoUpdate, cfg.AutoUpdate)

	ctrlChkBetaChannel = createChildControl(hInst, settingsHWND, font, "BUTTON", "Получать бета-версии обновлений (Beta-канал)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 170, 400, 22, idChkBetaChannel)
	setChecked(ctrlChkBetaChannel, cfg.BetaChannel)

	createChildControl(hInst, settingsHWND, font, "STATIC", "Исключённые процессы (по одному в строке, например mstsc.exe):",
		0, 0, 16, 202, 400, 18, 0)
	ctrlEditExcluded = createChildControl(hInst, settingsHWND, font, "EDIT", strings.Join(cfg.ExcludedPrograms, "\r\n"),
		ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN|WS_VSCROLL|WS_TABSTOP, WS_EX_CLIENTEDGE, 16, 222, 400, 110, idEditExcluded)

	createChildControl(hInst, settingsHWND, font, "STATIC", "Игнорируемые слова (по одному в строке):",
		0, 0, 16, 342, 400, 18, 0)
	ctrlEditIgnored = createChildControl(hInst, settingsHWND, font, "EDIT", strings.Join(cfg.IgnoredWords, "\r\n"),
		ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN|WS_VSCROLL|WS_TABSTOP, WS_EX_CLIENTEDGE, 16, 362, 400, 125, idEditIgnored)

	createChildControl(hInst, settingsHWND, font, "BUTTON", "Словарь...",
		BS_PUSHBUTTON|WS_TABSTOP, 0, 16, 502, 88, 28, idBtnUserDict)
	createChildControl(hInst, settingsHWND, font, "BUTTON", "Опечатки...",
		BS_PUSHBUTTON|WS_TABSTOP, 0, 112, 502, 96, 28, idBtnAutoCorrect)
	createChildControl(hInst, settingsHWND, font, "BUTTON", "Сохранить",
		BS_DEFPUSHBUTTON|WS_TABSTOP, 0, 236, 502, 86, 28, idBtnSave)
	createChildControl(hInst, settingsHWND, font, "BUTTON", "Отмена",
		BS_PUSHBUTTON|WS_TABSTOP, 0, 330, 502, 86, 28, idBtnCancel)

	procShowWindow.Call(settingsHWND, SW_SHOW)
	procSetForegroundWindow.Call(settingsHWND)
}
