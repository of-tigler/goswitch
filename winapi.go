package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	WH_KEYBOARD_LL = 13
	WH_MOUSE_LL    = 14

	WM_KEYDOWN               = 0x0100
	WM_KEYUP                 = 0x0101
	WM_SYSKEYDOWN            = 0x0104
	WM_SYSKEYUP              = 0x0105
	WM_LBUTTONDOWN           = 0x0201
	WM_RBUTTONDOWN           = 0x0204
	WM_MBUTTONDOWN           = 0x0207
	WM_INPUTLANGCHANGEREQUEST = 0x0050
	WM_COMMAND                = 0x0111
	WM_TIMER                  = 0x0113
	WM_CLOSE                  = 0x0010
	WM_DESTROY                = 0x0002
	WM_SETFONT                = 0x0030
	WM_GETTEXT                = 0x000D
	WM_GETTEXTLENGTH          = 0x000E
	WM_SETTEXT                = 0x000C
	WM_CTLCOLORSTATIC         = 0x0138
	WM_USER                   = 0x0400
	WM_TRAYICON               = WM_USER + 1
	WM_UPDATE_TRAY            = WM_USER + 2
	WM_RBUTTONUP              = 0x0205
	WM_LBUTTONDBLCLK          = 0x0203

	EM_GETSEL     = 0x00B0
	EM_SETSEL     = 0x00B1
	EM_REPLACESEL = 0x00C2

	SMTO_ABORTIFHUNG = 0x0002

	MONITOR_DEFAULTTONEAREST = 2
	SM_CXSCREEN              = 0
	SM_CYSCREEN              = 1

	WS_OVERLAPPED  = 0x00000000
	WS_CAPTION     = 0x00C00000
	WS_SYSMENU     = 0x00080000
	WS_MINIMIZEBOX = 0x00020000
	WS_MAXIMIZE    = 0x01000000
	WS_VISIBLE     = 0x10000000
	WS_CHILD       = 0x40000000
	WS_TABSTOP     = 0x00010000
	WS_BORDER      = 0x00800000
	WS_VSCROLL     = 0x00200000

	GWL_STYLE = ^uintptr(15) // -16

	QUNS_RUNNING_D3D_FULL_SCREEN = 3
	QUNS_PRESENTATION_MODE       = 4

	WS_EX_CLIENTEDGE = 0x00000200

	BS_PUSHBUTTON    = 0x00000000
	BS_DEFPUSHBUTTON = 0x00000001
	BS_AUTOCHECKBOX  = 0x00000003

	BM_GETCHECK   = 0x00F0
	BM_SETCHECK   = 0x00F1
	BST_UNCHECKED = 0
	BST_CHECKED   = 1

	ES_MULTILINE   = 0x0004
	ES_AUTOVSCROLL = 0x0040
	ES_WANTRETURN  = 0x1000

	SW_SHOW    = 5
	SW_RESTORE = 9

	COLOR_BTNFACE    = 15
	DEFAULT_GUI_FONT = 17

	INPUT_KEYBOARD    = 1
	KEYEVENTF_KEYUP   = 0x0002
	KEYEVENTF_UNICODE = 0x0004

	VK_BACK    = 0x08
	VK_TAB     = 0x09
	VK_RETURN  = 0x0D
	VK_SHIFT   = 0x10
	VK_CONTROL = 0x11
	VK_MENU    = 0x12
	VK_PAUSE   = 0x13
	VK_CAPITAL = 0x14
	VK_ESCAPE  = 0x1B
	VK_SPACE   = 0x20
	VK_LWIN    = 0x5B
	VK_RWIN    = 0x5C
	VK_LSHIFT  = 0xA0
	VK_RSHIFT  = 0xA1
	VK_LCONTROL = 0xA2
	VK_RCONTROL = 0xA3
	VK_LMENU   = 0xA4
	VK_RMENU   = 0xA5
	VK_OEM_2   = 0xBF

	MAGIC_EXTRA_INFO = 0x47535749 // "GSWI"

	NIM_ADD    = 0x00000000
	NIM_MODIFY = 0x00000001
	NIM_DELETE = 0x00000002

	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004

	TPM_RIGHTALIGN  = 0x0008
	TPM_BOTTOMALIGN = 0x0020
	TPM_RETURNCMD   = 0x0100

	MF_STRING    = 0x00000000
	MF_CHECKED   = 0x00000008
	MF_SEPARATOR = 0x00000800

	PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	procSetWindowsHookExW     = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx   = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx        = user32.NewProc("CallNextHookEx")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procGetForegroundWindow   = user32.NewProc("GetForegroundWindow")
	procGetGUIThreadInfo      = user32.NewProc("GetGUIThreadInfo")
	procGetWindowThreadProcId = user32.NewProc("GetWindowThreadProcessId")
	procGetKeyboardLayout     = user32.NewProc("GetKeyboardLayout")
	procGetKeyboardLayoutList = user32.NewProc("GetKeyboardLayoutList")
	procGetKeyState           = user32.NewProc("GetKeyState")
	procGetAsyncKeyState      = user32.NewProc("GetAsyncKeyState")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procSendInput             = user32.NewProc("SendInput")
	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procLoadIconW             = user32.NewProc("LoadIconW")
	procCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	procAppendMenuW           = user32.NewProc("AppendMenuW")
	procTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	procDestroyMenu           = user32.NewProc("DestroyMenu")
	procGetCursorPos          = user32.NewProc("GetCursorPos")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procMessageBoxW           = user32.NewProc("MessageBoxW")
	procDestroyIcon           = user32.NewProc("DestroyIcon")
	procGetClassNameW         = user32.NewProc("GetClassNameW")
	procSendMessageW          = user32.NewProc("SendMessageW")
	procSendMessageTimeoutW   = user32.NewProc("SendMessageTimeoutW")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procMonitorFromWindow     = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW       = user32.NewProc("GetMonitorInfoW")
	procGetShellWindow        = user32.NewProc("GetShellWindow")
	procGetDesktopWindow      = user32.NewProc("GetDesktopWindow")
	procIsIconic              = user32.NewProc("IsIconic")
	procIsWindowVisible       = user32.NewProc("IsWindowVisible")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procShowWindow            = user32.NewProc("ShowWindow")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procIsDialogMessageW      = user32.NewProc("IsDialogMessageW")
	procGetSysColorBrush      = user32.NewProc("GetSysColorBrush")
	procGetWindowLongW        = user32.NewProc("GetWindowLongW")
	procOpenClipboard         = user32.NewProc("OpenClipboard")
	procCloseClipboard        = user32.NewProc("CloseClipboard")
	procEmptyClipboard        = user32.NewProc("EmptyClipboard")
	procGetClipboardData      = user32.NewProc("GetClipboardData")
	procSetClipboardData      = user32.NewProc("SetClipboardData")
	procSetTimer              = user32.NewProc("SetTimer")
	procKillTimer             = user32.NewProc("KillTimer")

	procGetStockObject = gdi32.NewProc("GetStockObject")

	procGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procBeep                       = kernel32.NewProc("Beep")

	procShellNotifyIconW             = shell32.NewProc("Shell_NotifyIconW")
	procSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")
)

type POINT struct {
	X, Y int32
}

type RECT struct {
	Left, Top, Right, Bottom int32
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type MSG struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type KEYBDINPUT struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type INPUT struct {
	Type uint32
	Ki   KEYBDINPUT
	Pad  [8]byte
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

func isKeyDown(vk int) bool {
	ret, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return (ret & 0x8000) != 0
}

func isCapsLockOn() bool {
	ret, _, _ := procGetKeyState.Call(uintptr(VK_CAPITAL))
	return (ret & 0x0001) != 0
}

type GUITHREADINFO struct {
	CbSize        uint32
	Flags         uint32
	HwndActive    uintptr
	HwndFocus     uintptr
	HwndCapture   uintptr
	HwndMenuOwner uintptr
	HwndMoveSize  uintptr
	HwndCaret     uintptr
	RcCaret       struct{ Left, Top, Right, Bottom int32 }
}

func getForegroundLang() (uintptr, Lang) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0, LangUnknown
	}
	tid, _, _ := procGetWindowThreadProcId.Call(hwnd, 0)

	// Try GetGUIThreadInfo to get the actual focused child window/thread (crucial for Electron/Chrome/UWP)
	var gti GUITHREADINFO
	gti.CbSize = uint32(unsafe.Sizeof(gti))
	if ok, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gti))); ok != 0 && gti.HwndFocus != 0 {
		focusTid, _, _ := procGetWindowThreadProcId.Call(gti.HwndFocus, 0)
		if focusTid != 0 {
			tid = focusTid
		}
	}

	hkl, _, _ := procGetKeyboardLayout.Call(tid)
	langID := uint16(hkl & 0xFFFF)
	if langID == uint16(LangRU) {
		return hwnd, LangRU
	}
	if langID == uint16(LangEN) {
		return hwnd, LangEN
	}
	// Fallback: primary language ID (0x09 = English, 0x19 = Russian)
	primLang := langID & 0x03FF
	if primLang == 0x19 {
		return hwnd, LangRU
	}
	if primLang == 0x09 {
		return hwnd, LangEN
	}
	return hwnd, LangUnknown
}

func getHKLForLang(target Lang) uintptr {
	var hkls [16]uintptr
	n, _, _ := procGetKeyboardLayoutList.Call(16, uintptr(unsafe.Pointer(&hkls[0])))
	for i := 0; i < int(n); i++ {
		if uint16(hkls[i]&0xFFFF) == uint16(target) {
			return hkls[i]
		}
	}
	// Fallback: match primary language ID (e.g. EN-GB 0x0809, EN-CA 0x1009)
	targetPrim := uint16(target) & 0x03FF
	for i := 0; i < int(n); i++ {
		if (uint16(hkls[i]&0xFFFF) & 0x03FF) == targetPrim {
			return hkls[i]
		}
	}
	return 0
}

func switchWindowLayout(hwnd uintptr, target Lang) {
	hkl := getHKLForLang(target)
	if hkl == 0 || hwnd == 0 {
		return
	}
	focusHwnd := getFocusedControl(hwnd)
	if focusHwnd != 0 && focusHwnd != hwnd {
		procPostMessageW.Call(focusHwnd, WM_INPUTLANGCHANGEREQUEST, 0, hkl)
	}
	procPostMessageW.Call(hwnd, WM_INPUTLANGCHANGEREQUEST, 0, hkl)
}

func getForegroundProcessName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var pid uint32
	procGetWindowThreadProcId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	hProc, _, _ := procOpenProcess.Call(PROCESS_QUERY_LIMITED_INFORMATION, 0, uintptr(pid))
	if hProc == 0 {
		return ""
	}
	defer procCloseHandle.Call(hProc)

	var buf [260]uint16
	size := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageNameW.Call(hProc, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if ret == 0 {
		return ""
	}
	fullPath := syscall.UTF16ToString(buf[:size])
	return strings.ToLower(filepath.Base(fullPath))
}

func sendVK(vk uint16, count int) {
	if count <= 0 {
		return
	}
	inputs := make([]INPUT, 0, count*2)
	for i := 0; i < count; i++ {
		inputs = append(inputs,
			INPUT{
				Type: INPUT_KEYBOARD,
				Ki: KEYBDINPUT{
					WVk:         vk,
					DwExtraInfo: MAGIC_EXTRA_INFO,
				},
			},
			INPUT{
				Type: INPUT_KEYBOARD,
				Ki: KEYBDINPUT{
					WVk:         vk,
					DwFlags:     KEYEVENTF_KEYUP,
					DwExtraInfo: MAGIC_EXTRA_INFO,
				},
			},
		)
	}
	procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

func sendUnicodeString(s string) {
	if s == "" {
		return
	}
	units := utf16.Encode([]rune(s))
	inputs := make([]INPUT, 0, len(units)*2)
	for _, u := range units {
		inputs = append(inputs,
			INPUT{
				Type: INPUT_KEYBOARD,
				Ki: KEYBDINPUT{
					WScan:       u,
					DwFlags:     KEYEVENTF_UNICODE,
					DwExtraInfo: MAGIC_EXTRA_INFO,
				},
			},
			INPUT{
				Type: INPUT_KEYBOARD,
				Ki: KEYBDINPUT{
					WScan:       u,
					DwFlags:     KEYEVENTF_UNICODE | KEYEVENTF_KEYUP,
					DwExtraInfo: MAGIC_EXTRA_INFO,
				},
			},
		)
	}
	procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

func getFocusedControl(hwnd uintptr) uintptr {
	if hwnd == 0 {
		return 0
	}
	tid, _, _ := procGetWindowThreadProcId.Call(hwnd, 0)
	var gti GUITHREADINFO
	gti.CbSize = uint32(unsafe.Sizeof(gti))
	if ok, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gti))); ok != 0 && gti.HwndFocus != 0 {
		return gti.HwndFocus
	}
	return hwnd
}

func getWindowClassName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func isSmartEditControl(hwnd uintptr) bool {
	cls := strings.ToUpper(getWindowClassName(hwnd))
	return cls == "EDIT" || strings.Contains(cls, "RICHEDIT")
}

// replaceTextDirect replaces eraseCount characters before the caret in standard Win32 EDIT/RICHEDIT controls
// using EM_GETSEL, EM_SETSEL, and EM_REPLACESEL. Returns false if the control does not support it.
func replaceTextDirect(focusHwnd uintptr, eraseCount int, text string) bool {
	if focusHwnd == 0 || eraseCount < 0 {
		return false
	}
	var startPos, endPos uint32
	var res uintptr
	ok, _, _ := procSendMessageTimeoutW.Call(
		focusHwnd,
		EM_GETSEL,
		uintptr(unsafe.Pointer(&startPos)),
		uintptr(unsafe.Pointer(&endPos)),
		SMTO_ABORTIFHUNG,
		100,
		uintptr(unsafe.Pointer(&res)),
	)
	if ok == 0 || startPos != endPos || endPos < uint32(eraseCount) {
		return false
	}

	selStart := endPos - uint32(eraseCount)
	ok, _, _ = procSendMessageTimeoutW.Call(
		focusHwnd,
		EM_SETSEL,
		uintptr(selStart),
		uintptr(endPos),
		SMTO_ABORTIFHUNG,
		100,
		uintptr(unsafe.Pointer(&res)),
	)
	if ok == 0 {
		return false
	}

	ptr, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	ok, _, _ = procSendMessageTimeoutW.Call(
		focusHwnd,
		EM_REPLACESEL,
		1,
		uintptr(unsafe.Pointer(ptr)),
		SMTO_ABORTIFHUNG,
		100,
		uintptr(unsafe.Pointer(&res)),
	)
	return ok != 0
}

func isFullscreenWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	shellHwnd, _, _ := procGetShellWindow.Call()
	desktopHwnd, _, _ := procGetDesktopWindow.Call()
	if hwnd == shellHwnd || hwnd == desktopHwnd {
		return false
	}
	if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		return false
	}

	cls := getWindowClassName(hwnd)
	switch cls {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return false
	}

	// Authoritative Windows check for D3D fullscreen games / presentation mode
	var state uint32
	if hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state))); hr == 0 {
		if state == QUNS_RUNNING_D3D_FULL_SCREEN || state == QUNS_PRESENTATION_MODE {
			return true
		}
	}

	// Normal maximized windows with a title bar (even with auto-hide taskbar) are NOT fullscreen games
	style, _, _ := procGetWindowLongW.Call(hwnd, GWL_STYLE)
	if (style&WS_CAPTION) == WS_CAPTION && (style&WS_MAXIMIZE) == WS_MAXIMIZE {
		return false
	}

	var rc RECT
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return false
	}

	var monRc RECT
	hMon, _, _ := procMonitorFromWindow.Call(hwnd, MONITOR_DEFAULTTONEAREST)
	if hMon != 0 {
		var mi MONITORINFO
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			monRc = mi.RcMonitor
		}
	}
	if monRc.Right == 0 && monRc.Bottom == 0 {
		w, _, _ := procGetSystemMetrics.Call(SM_CXSCREEN)
		h, _, _ := procGetSystemMetrics.Call(SM_CYSCREEN)
		monRc = RECT{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}
	}

	return rc.Left <= monRc.Left && rc.Top <= monRc.Top && rc.Right >= monRc.Right && rc.Bottom >= monRc.Bottom
}

func getWindowText(hwnd uintptr) string {
	n, _, _ := procSendMessageW.Call(hwnd, WM_GETTEXTLENGTH, 0, 0)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procSendMessageW.Call(hwnd, WM_GETTEXT, n+1, uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf)
}

func setWindowText(hwnd uintptr, s string) {
	ptr, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return
	}
	procSendMessageW.Call(hwnd, WM_SETTEXT, 0, uintptr(unsafe.Pointer(ptr)))
}

const (
	CF_UNICODETEXT = 13
	GMEM_MOVEABLE  = 0x0002
)

func getClipboardText() (string, bool) {
	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return "", false
	}
	defer procCloseClipboard.Call()

	hData, _, _ := procGetClipboardData.Call(CF_UNICODETEXT)
	if hData == 0 {
		return "", false
	}
	ptr, _, _ := procGlobalLock.Call(hData)
	if ptr == 0 {
		return "", false
	}
	defer procGlobalUnlock.Call(hData)

	// Scan for NUL terminator (cap at 1M UTF-16 code units for safety)
	const maxUnits = 1 << 20
	slice := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), maxUnits)
	n := 0
	for n < maxUnits && slice[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(slice[:n]), true
}

func setClipboardText(s string) bool {
	units, err := syscall.UTF16FromString(s)
	if err != nil {
		return false
	}
	sizeBytes := uintptr(len(units) * 2)
	hMem, _, _ := procGlobalAlloc.Call(GMEM_MOVEABLE, sizeBytes)
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(units))
	copy(dst, units)
	procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(CF_UNICODETEXT, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	return true
}

// sendCtrlKey releases Shift/Alt if held (e.g. during Shift+Pause or Alt+Pause) and sends Ctrl+<vk>.
func sendCtrlKey(vk uint16) {
	inputs := []INPUT{
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: VK_LSHIFT, DwFlags: KEYEVENTF_KEYUP, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: VK_RSHIFT, DwFlags: KEYEVENTF_KEYUP, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: VK_LMENU, DwFlags: KEYEVENTF_KEYUP, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: VK_RMENU, DwFlags: KEYEVENTF_KEYUP, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: VK_CONTROL, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: vk, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: vk, DwFlags: KEYEVENTF_KEYUP, DwExtraInfo: MAGIC_EXTRA_INFO}},
		{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{WVk: VK_CONTROL, DwFlags: KEYEVENTF_KEYUP, DwExtraInfo: MAGIC_EXTRA_INFO}},
	}
	procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

// playFeedbackSound plays a short subtle tick on auto-switch or auto-correct without blocking input.
func playFeedbackSound(isSwitch bool) {
	freq := uintptr(650)
	if isSwitch {
		freq = 900
	}
	go func() {
		procBeep.Call(freq, 22)
	}()
}
