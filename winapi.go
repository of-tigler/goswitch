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
	WM_COMMAND               = 0x0111
	WM_DESTROY               = 0x0002
	WM_USER                  = 0x0400
	WM_TRAYICON              = WM_USER + 1
	WM_RBUTTONUP             = 0x0205
	WM_LBUTTONDBLCLK         = 0x0203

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

	procGetModuleHandleW        = kernel32.NewProc("GetModuleHandleW")
	procOpenProcess             = kernel32.NewProc("OpenProcess")
	procCloseHandle             = kernel32.NewProc("CloseHandle")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
)

type POINT struct {
	X, Y int32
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
	return 0
}

func switchWindowLayout(hwnd uintptr, target Lang) {
	hkl := getHKLForLang(target)
	if hkl != 0 && hwnd != 0 {
		procPostMessageW.Call(hwnd, WM_INPUTLANGCHANGEREQUEST, 0, hkl)
	}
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
