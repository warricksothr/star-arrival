// Package win is everything StarArrival asks of Windows: a window that draws
// over the game, a tray icon, sound, the clipboard and encryption.
//
// It never opens the game's process. It finds the game's window by its class
// and title, and asks Windows where it is.
package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	winmm    = windows.NewLazySystemDLL("winmm.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	appendMenu                    = user32.NewProc("AppendMenuW")
	clientToScreen                = user32.NewProc("ClientToScreen")
	closeClipboard                = user32.NewProc("CloseClipboard")
	createIconFromResourceEx      = user32.NewProc("CreateIconFromResourceEx")
	createPopupMenu               = user32.NewProc("CreatePopupMenu")
	createWindowEx                = user32.NewProc("CreateWindowExW")
	defWindowProc                 = user32.NewProc("DefWindowProcW")
	destroyMenu                   = user32.NewProc("DestroyMenu")
	dispatchMessage               = user32.NewProc("DispatchMessageW")
	findWindowEx                  = user32.NewProc("FindWindowExW")
	getAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	getClassName                  = user32.NewProc("GetClassNameW")
	getClientRect                 = user32.NewProc("GetClientRect")
	getClipboardData              = user32.NewProc("GetClipboardData")
	getCursorPos                  = user32.NewProc("GetCursorPos")
	getDC                         = user32.NewProc("GetDC")
	getForegroundWindow           = user32.NewProc("GetForegroundWindow")
	getMessage                    = user32.NewProc("GetMessageW")
	getSystemMetrics              = user32.NewProc("GetSystemMetrics")
	getWindowText                 = user32.NewProc("GetWindowTextW")
	isIconic                      = user32.NewProc("IsIconic")
	isWindowVisible               = user32.NewProc("IsWindowVisible")
	killTimer                     = user32.NewProc("KillTimer")
	openClipboard                 = user32.NewProc("OpenClipboard")
	postMessage                   = user32.NewProc("PostMessageW")
	postQuitMessage               = user32.NewProc("PostQuitMessage")
	registerClassEx               = user32.NewProc("RegisterClassExW")
	registerWindowMessage         = user32.NewProc("RegisterWindowMessageW")
	releaseDC                     = user32.NewProc("ReleaseDC")
	setForegroundWindow           = user32.NewProc("SetForegroundWindow")
	setProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	setTimer                      = user32.NewProc("SetTimer")
	setWindowPos                  = user32.NewProc("SetWindowPos")
	showWindow                    = user32.NewProc("ShowWindow")
	trackPopupMenu                = user32.NewProc("TrackPopupMenu")
	updateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")

	bitBlt             = gdi32.NewProc("BitBlt")
	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection   = gdi32.NewProc("CreateDIBSection")
	deleteDC           = gdi32.NewProc("DeleteDC")
	deleteObject       = gdi32.NewProc("DeleteObject")
	gdiFlush           = gdi32.NewProc("GdiFlush")
	selectObject       = gdi32.NewProc("SelectObject")

	shellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	playSound       = winmm.NewProc("PlaySoundW")
	globalLock      = kernel32.NewProc("GlobalLock")
	globalUnlock    = kernel32.NewProc("GlobalUnlock")
)

const (
	wmTimer     = 0x0113
	wmCommand   = 0x0111
	wmRButtonUp = 0x0205
	wmLButtonUp = 0x0202
	wmApp       = 0x8000
	wmWork      = wmApp + 1 // the queue has something in it
	wmTray      = wmApp + 2 // the mouse is on the tray icon
)

type point struct{ x, y int32 }

type size struct{ cx, cy int32 }

type rect struct{ left, top, right, bottom int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassEx struct {
	size, style            uint32
	wndProc                uintptr
	clsExtra, wndExtra     int32
	instance, icon, cursor uintptr
	background             uintptr
	menuName, className    *uint16
	iconSm                 uintptr
}

type bitmapInfoHeader struct {
	size                         uint32
	width, height                int32
	planes, bitCount             uint16
	compression, sizeImage       uint32
	xPelsPerMeter, yPelsPerMeter int32
	clrUsed, clrImportant        uint32
}

type blendFunction struct{ op, flags, alpha, format byte }

type notifyIconData struct {
	size             uint32
	hwnd             uintptr
	id               uint32
	flags            uint32
	callbackMessage  uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             windows.GUID
	balloonIcon      uintptr
}

// put copies a string into a fixed field, cutting it to fit.
func put(dst []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	n := copy(dst[:len(dst)-1], u)
	dst[n] = 0
}

func utf16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		panic(err) // only for strings with a NUL, and all callers pass their own
	}
	return p
}

func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

// textOf calls a function that fills a UTF-16 buffer from a window.
func textOf(get *windows.LazyProc, hwnd uintptr) string {
	var buf [256]uint16
	n, _, _ := get.Call(hwnd, ptr(&buf[0]), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n])
}
