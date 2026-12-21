package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	menuToggleEnabled     = 1001
	menuToggleAutoCorrect = 1002
	menuToggleAutostart   = 1003
	menuOpenConfig        = 1004
	menuReloadDicts       = 1005
	menuCheckUpdate       = 1006
	menuAbout             = 1007
	menuExit              = 1008
)

var (
	globalSwitcher *Switcher
	kbdHook        uintptr
	mouseHook      uintptr
	mainHWND       uintptr
	iconActive     uintptr
	iconPaused     uintptr
)

func kbdHookProc(nCode int32, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && (wParam == WM_KEYDOWN || wParam == WM_SYSKEYDOWN) {
		kb := (*KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		if kb.DwExtraInfo != MAGIC_EXTRA_INFO {
			if globalSwitcher != nil && globalSwitcher.HandleKey(kb.VkCode) {
				return 1
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(kbdHook, uintptr(nCode), wParam, lParam)
	return ret
}

func mouseHookProc(nCode int32, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 {
		if wParam == WM_LBUTTONDOWN || wParam == WM_RBUTTONDOWN || wParam == WM_MBUTTONDOWN {
			if globalSwitcher != nil {
				globalSwitcher.ClearBuffer()
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(mouseHook, uintptr(nCode), wParam, lParam)
	return ret
}

func isAutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("GoSwitch")
	return err == nil
}

func setAutostart(enable bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if enable {
		exe, err := os.Executable()
		if err == nil {
			_ = k.SetStringValue("GoSwitch", `"`+exe+`"`)
		}
	} else {
		_ = k.DeleteValue("GoSwitch")
	}
}

func showTrayMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	enabledFlags := uintptr(MF_STRING)
	if globalSwitcher.IsEnabled() {
		enabledFlags |= MF_CHECKED
	}
	acFlags := uintptr(MF_STRING)
	if globalSwitcher.IsAutoCorrectEnabled() {
		acFlags |= MF_CHECKED
	}
	autoFlags := uintptr(MF_STRING)
	if isAutostartEnabled() {
		autoFlags |= MF_CHECKED
	}

	sEnabled, _ := syscall.UTF16PtrFromString("Автопереключение (вкл/выкл)")
	sAutoCorrect, _ := syscall.UTF16PtrFromString("Автоисправление опечаток (вкл/выкл)")
	sAuto, _ := syscall.UTF16PtrFromString("Запускать с Windows (автозапуск)")
	sConfig, _ := syscall.UTF16PtrFromString("Настройки...")
	sReload, _ := syscall.UTF16PtrFromString("Перезагрузить словари")
	sUpdate, _ := syscall.UTF16PtrFromString("Проверить обновления...")
	sAbout, _ := syscall.UTF16PtrFromString("О приложении")
	sExit, _ := syscall.UTF16PtrFromString("Выход")

	procAppendMenuW.Call(hMenu, enabledFlags, menuToggleEnabled, uintptr(unsafe.Pointer(sEnabled)))
	procAppendMenuW.Call(hMenu, acFlags, menuToggleAutoCorrect, uintptr(unsafe.Pointer(sAutoCorrect)))
	procAppendMenuW.Call(hMenu, autoFlags, menuToggleAutostart, uintptr(unsafe.Pointer(sAuto)))
	procAppendMenuW.Call(hMenu, MF_STRING, menuOpenConfig, uintptr(unsafe.Pointer(sConfig)))
	procAppendMenuW.Call(hMenu, MF_STRING, menuReloadDicts, uintptr(unsafe.Pointer(sReload)))
	procAppendMenuW.Call(hMenu, MF_STRING, menuCheckUpdate, uintptr(unsafe.Pointer(sUpdate)))
	procAppendMenuW.Call(hMenu, MF_SEPARATOR, 0, 0)
	procAppendMenuW.Call(hMenu, MF_STRING, menuAbout, uintptr(unsafe.Pointer(sAbout)))
	procAppendMenuW.Call(hMenu, MF_STRING, menuExit, uintptr(unsafe.Pointer(sExit)))

	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(hMenu, TPM_RETURNCMD|TPM_RIGHTALIGN|TPM_BOTTOMALIGN, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)

	switch cmd {
	case menuToggleEnabled:
		globalSwitcher.ToggleEnabled()
		updateTrayIcon(hwnd)
	case menuToggleAutoCorrect:
		globalSwitcher.ToggleAutoCorrect()
	case menuToggleAutostart:
		setAutostart(!isAutostartEnabled())
	case menuOpenConfig:
		openSettingsWindow()
	case menuReloadDicts:
		globalSwitcher.ReloadDictionaries()
	case menuCheckUpdate:
		go checkUpdateInteractive(hwnd)
	case menuAbout:
		showAboutDialog(hwnd)
	case menuExit:
		procPostQuitMessage.Call(0)
	}
}

func checkUpdateInteractive(hwnd uintptr) {
	cfg := globalSwitcher.GetConfig()
	remoteVer, dlURL, hasUpdate, err := checkForUpdate(cfg.UpdateURL, cfg.UpdateToken, cfg.BetaChannel)
	title, _ := syscall.UTF16PtrFromString("Обновление GoSwitch")
	if err != nil {
		msg, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Не удалось проверить обновления:\n%v", err))
		procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10030) // MB_ICONWARNING | MB_SETFOREGROUND
		return
	}
	if !hasUpdate {
		msg, _ := syscall.UTF16PtrFromString(fmt.Sprintf("У вас установлена актуальная версия GoSwitch (%s).", AppVersion))
		procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10040) // MB_ICONINFORMATION | MB_SETFOREGROUND
		return
	}
	prompt, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Доступна новая версия GoSwitch: %s (текущая %s).\n\nОбновить и перезапустить сейчас?", remoteVer, AppVersion))
	// MB_YESNO (0x4) | MB_ICONQUESTION (0x20) | MB_SETFOREGROUND (0x10000)
	res, _, _ := procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(prompt)), uintptr(unsafe.Pointer(title)), 0x10024)
	if res != 6 { // IDYES = 6
		return
	}
	if err := downloadAndApplyUpdate(dlURL, cfg.UpdateToken); err != nil {
		msg, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Ошибка при установке обновления:\n%v", err))
		procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10010) // MB_ICONERROR | MB_SETFOREGROUND
		return
	}
	procPostMessageW.Call(hwnd, WM_CLOSE, 0, 0)
}

func showAboutDialog(hwnd uintptr) {
	title, _ := syscall.UTF16PtrFromString("О приложении GoSwitch")
	msgText := fmt.Sprintf(
		"GoSwitch %s\n"+
			"Лёгкий нативный автопереключатель раскладки EN ↔ RU на Go.\n\n"+
			"Статистика текущей сессии:\n"+
			"• Переключено слов: %d\n"+
			"• Исправлено опечаток/регистра: %d\n\n"+
			"Возможности:\n"+
			"• Умное переключение раскладки (словари ~100 000 слов + N-gram модель + user_dict.txt).\n"+
			"• Автоисправление: дефисы (какойто → какой-то, помоему → по-моему), апострофы (dont → don't), регистр (ПРивет → Привет, пРИВЕТ → Привет) и опечатки (привте/приивет → привет).\n"+
			"• Pause/Break — перевод слова или откат с добавлением в исключения.\n"+
			"• Shift + Pause/Break — перевод выделенного текста/фразы целиком.\n"+
			"• Автопауза в полноэкранных играх (Game Mode) и OTA-обновления (Stable / Beta).\n\n"+
			"Файл настроек:\n%s\n"+
			"Пользовательский словарь:\n%s\n"+
			"Правила автоисправления:\n%s",
		AppVersion,
		globalSwitcher.SwitchCount(),
		globalSwitcher.CorrectCount(),
		getConfigPath(),
		getUserDictPath(),
		getAutoCorrectPath(),
	)
	text, _ := syscall.UTF16PtrFromString(msgText)
	// MB_OK (0x0) | MB_ICONINFORMATION (0x40) | MB_SETFOREGROUND (0x10000)
	procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10040)
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_TRAYICON:
		if lParam == WM_RBUTTONUP || lParam == WM_LBUTTONDBLCLK {
			showTrayMenu(hwnd)
		}
		return 0
	case WM_UPDATE_TRAY:
		updateTrayIcon(hwnd)
		return 0
	case WM_DESTROY:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func formatTrayTip() string {
	swCount := int64(0)
	acCount := int64(0)
	enabled := true
	if globalSwitcher != nil {
		swCount = globalSwitcher.SwitchCount()
		acCount = globalSwitcher.CorrectCount()
		enabled = globalSwitcher.IsEnabled()
	}
	state := "ВКЛ"
	if !enabled {
		state = "ВЫКЛ"
	}
	return fmt.Sprintf("GoSwitch %s: %s | Перекл: %d | Опечатки: %d", AppVersion, state, swCount, acCount)
}

func updateTrayIcon(hwnd uintptr) {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = NIF_TIP | NIF_ICON
	tip := formatTrayTip()
	nid.HIcon = iconActive
	if !globalSwitcher.IsEnabled() {
		nid.HIcon = iconPaused
	}
	tipUTF16, _ := syscall.UTF16FromString(tip)
	copy(nid.SzTip[:], tipUTF16)
	procShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

func addTrayIcon(hwnd uintptr) {
	iconActive = buildTrayIcon(true)
	iconPaused = buildTrayIcon(false)
	if iconActive == 0 {
		iconActive, _, _ = procLoadIconW.Call(0, 32512)
	}
	if iconPaused == 0 {
		iconPaused = iconActive
	}

	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	nid.UCallbackMessage = WM_TRAYICON
	tip := formatTrayTip()
	nid.HIcon = iconActive
	if !globalSwitcher.IsEnabled() {
		nid.HIcon = iconPaused
	}
	tipUTF16, _ := syscall.UTF16FromString(tip)
	copy(nid.SzTip[:], tipUTF16)
	procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
}

func removeTrayIcon(hwnd uintptr) {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
	if iconActive != 0 {
		procDestroyIcon.Call(iconActive)
	}
	if iconPaused != 0 && iconPaused != iconActive {
		procDestroyIcon.Call(iconPaused)
	}
}

func logErr(format string, args ...any) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	p := filepath.Join(filepath.Dir(exe), "goswitch.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}

func main() {
	runtime.LockOSThread()
	cleanupOldBinary()
	defer func() {
		if r := recover(); r != nil {
			logErr("PANIC: %v", r)
		}
	}()
	det, err := NewDetector()
	if err != nil {
		logErr("NewDetector error: %v", err)
		return
	}
	userDictPath := getUserDictPath()
	ensureDefaultUserDict(userDictPath)
	if err := det.LoadUserDict(userDictPath); err != nil {
		logErr("LoadUserDict error: %v", err)
	}
	ac := NewAutoCorrector(det)
	autoCorrectPath := getAutoCorrectPath()
	ensureDefaultAutoCorrectFile(autoCorrectPath)
	if err := ac.LoadUserRules(autoCorrectPath); err != nil {
		logErr("LoadUserRules error: %v", err)
	}
	cfg := loadConfig()
	globalSwitcher = NewSwitcher(det, ac, cfg)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("GoSwitchTrayClass")

	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winName, _ := syscall.UTF16PtrFromString("GoSwitch")
	mainHWND, _, _ = procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(winName)), 0, 0, 0, 0, 0, 0, 0, hInst, 0)

	addTrayIcon(mainHWND)
	defer removeTrayIcon(mainHWND)
	globalSwitcher.onSwitch = func() {
		procPostMessageW.Call(mainHWND, WM_UPDATE_TRAY, 0, 0)
	}
	startAutoUpdateLoop()

	kbdHook, _, _ = procSetWindowsHookExW.Call(WH_KEYBOARD_LL, syscall.NewCallback(kbdHookProc), hInst, 0)
	if kbdHook != 0 {
		defer procUnhookWindowsHookEx.Call(kbdHook)
	}

	mouseHook, _, _ = procSetWindowsHookExW.Call(WH_MOUSE_LL, syscall.NewCallback(mouseHookProc), hInst, 0)
	if mouseHook != 0 {
		defer procUnhookWindowsHookEx.Call(mouseHook)
	}

	var msg MSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if settingsHWND != 0 {
			if handled, _, _ := procIsDialogMessageW.Call(settingsHWND, uintptr(unsafe.Pointer(&msg))); handled != 0 {
				continue
			}
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
