package main

import (
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	idChkEnabled    = 2001
	idChkLiveSwitch = 2002
	idChkAutostart  = 2003
	idChkFullscreen = 2004
	idChkAutoUpdate = 2005
	idEditExcluded  = 2006
	idEditIgnored   = 2007
	idBtnSave       = 2008
	idBtnCancel     = 2009
	idBtnUserDict   = 2010
)

var (
	settingsOnce        sync.Once
	settingsHWND        uintptr
	ctrlChkEnabled      uintptr
	ctrlChkLiveSwitch   uintptr
	ctrlChkAutostart    uintptr
	ctrlChkFullscreen   uintptr
	ctrlChkAutoUpdate   uintptr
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
			autostart := isChecked(ctrlChkAutostart)
			fullscreen := isChecked(ctrlChkFullscreen)
			autoUpdate := isChecked(ctrlChkAutoUpdate)
			excluded := splitLines(getWindowText(ctrlEditExcluded), true)
			ignored := splitLines(getWindowText(ctrlEditIgnored), false)

			prev := globalSwitcher.GetConfig()
			cfg := Config{
				Enabled:           enabled,
				LiveSwitch:        liveSwitch,
				PauseInFullscreen: fullscreen,
				AutoUpdate:        autoUpdate,
				UpdateURL:         prev.UpdateURL,
				UpdateToken:       prev.UpdateToken,
				ExcludedPrograms:  excluded,
				IgnoredWords:      ignored,
			}
			globalSwitcher.UpdateConfig(cfg)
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

	const winW, winH = 440, 526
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
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 14, 390, 22, idChkEnabled)
	setChecked(ctrlChkEnabled, cfg.Enabled)

	ctrlChkLiveSwitch = createChildControl(hInst, settingsHWND, font, "BUTTON", "Переключать при наборе (как Punto Switcher)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 40, 390, 22, idChkLiveSwitch)
	setChecked(ctrlChkLiveSwitch, cfg.LiveSwitch)

	ctrlChkAutostart = createChildControl(hInst, settingsHWND, font, "BUTTON", "Запускать вместе с Windows (автозапуск)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 66, 390, 22, idChkAutostart)
	setChecked(ctrlChkAutostart, isAutostartEnabled())

	ctrlChkFullscreen = createChildControl(hInst, settingsHWND, font, "BUTTON", "Пауза в полноэкранных приложениях и играх (Game Mode)",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 92, 390, 22, idChkFullscreen)
	setChecked(ctrlChkFullscreen, cfg.PauseInFullscreen)

	ctrlChkAutoUpdate = createChildControl(hInst, settingsHWND, font, "BUTTON", "Автоматически проверять и устанавливать обновления",
		BS_AUTOCHECKBOX|WS_TABSTOP, 0, 16, 118, 390, 22, idChkAutoUpdate)
	setChecked(ctrlChkAutoUpdate, cfg.AutoUpdate)

	createChildControl(hInst, settingsHWND, font, "STATIC", "Исключённые процессы (по одному в строке, например mstsc.exe):",
		0, 0, 16, 150, 390, 18, 0)
	ctrlEditExcluded = createChildControl(hInst, settingsHWND, font, "EDIT", strings.Join(cfg.ExcludedPrograms, "\r\n"),
		ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN|WS_VSCROLL|WS_TABSTOP, WS_EX_CLIENTEDGE, 16, 170, 392, 110, idEditExcluded)

	createChildControl(hInst, settingsHWND, font, "STATIC", "Игнорируемые слова (по одному в строке):",
		0, 0, 16, 290, 390, 18, 0)
	ctrlEditIgnored = createChildControl(hInst, settingsHWND, font, "EDIT", strings.Join(cfg.IgnoredWords, "\r\n"),
		ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN|WS_VSCROLL|WS_TABSTOP, WS_EX_CLIENTEDGE, 16, 310, 392, 125, idEditIgnored)

	createChildControl(hInst, settingsHWND, font, "BUTTON", "Словарь...",
		BS_PUSHBUTTON|WS_TABSTOP, 0, 16, 448, 96, 28, idBtnUserDict)
	createChildControl(hInst, settingsHWND, font, "BUTTON", "Сохранить",
		BS_DEFPUSHBUTTON|WS_TABSTOP, 0, 228, 448, 86, 28, idBtnSave)
	createChildControl(hInst, settingsHWND, font, "BUTTON", "Отмена",
		BS_PUSHBUTTON|WS_TABSTOP, 0, 322, 448, 86, 28, idBtnCancel)

	procShowWindow.Call(settingsHWND, SW_SHOW)
	procSetForegroundWindow.Call(settingsHWND)
}
