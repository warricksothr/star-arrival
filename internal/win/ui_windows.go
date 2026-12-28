package win

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/warricksothr/star-arrival/internal/render"
	"github.com/warricksothr/star-arrival/internal/title"
)

const (
	timerDraw = 1
	timerKeys = 2
	timerRest = 3
)

// Item is a line in the tray menu. One without a Do or Sub is a label, and a
// zero Item is a divider.
type Item struct {
	Text    string
	Checked bool
	Do      func()
	Sub     []Item
}

// UI is the tray icon and the overlay. Its methods may be called from any
// goroutine; functions given to it run on the goroutine in Run.
type UI struct {
	// Menu builds the tray menu each time it opens.
	Menu func() []Item
	// Replay is called when the player presses Ctrl+Alt+F8 in the game.
	Replay func()
	// Style returns how titles look, and the typing volume, 1 at 100%.
	Style func() (render.Style, float64)
	// Pictures reports whether to take a picture of each title.
	Pictures func() bool
	// Picture is called with a picture of the game once a title is fully
	// typed, or with why there is none. It runs on a goroutine of its own.
	Picture func(title.Title, image.Image, error)

	name    string
	hwnd    uintptr // hidden; owns the tray icon and the timers
	icon    uintptr
	overlay overlay
	actions []func() // of the menu last opened
	held    bool     // the replay keys are down

	taskbarCreated uint32

	mu    sync.Mutex
	queue []func()
}

// the callbacks Windows makes have no room for a receiver.
var current *UI

// NewUI creates the windows and the tray icon. The caller must have locked its
// goroutine to its thread, and must call Run from it.
func NewUI(name string) (*UI, error) {
	const perMonitorV2 = ^uintptr(3) // -4
	setProcessDpiAwarenessContext.Call(perMonitorV2)

	u := &UI{name: name}
	u.overlay.cut = func(why string) {
		if u.Pictures() {
			go u.Picture(u.overlay.title, nil, fmt.Errorf("the title ended before it was fully typed: %s", why))
		}
	}
	current = u
	class := utf16("StarArrival")
	wc := wndClassEx{wndProc: windows.NewCallback(windowProc), className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	if ok, _, err := registerClassEx.Call(ptr(&wc)); ok == 0 {
		return nil, err
	}
	var err error
	const popup = 0x80000000
	if u.hwnd, _, err = createWindowEx.Call(0, ptr(class), ptr(utf16(name)), popup, 0, 0, 0, 0, 0, 0, 0, 0); u.hwnd == 0 {
		return nil, err
	}
	// Not a tool window, because recording programs skip those. noActivate
	// already keeps it off the taskbar.
	const topmost, transparent, layered, noActivate = 0x8, 0x20, 0x80000, 0x8000000
	u.overlay.hwnd, _, err = createWindowEx.Call(topmost|transparent|layered|noActivate,
		ptr(class), ptr(utf16(name+" - Overlay")), popup, 0, 0, 1, 1, 0, 0, 0, 0)
	if u.overlay.hwnd == 0 {
		return nil, err
	}
	if u.overlay.dc, _, err = createCompatibleDC.Call(0); u.overlay.dc == 0 {
		return nil, err
	}
	created, _, _ := registerWindowMessage.Call(ptr(utf16("TaskbarCreated")))
	u.taskbarCreated = uint32(created)
	b := iconPNG(32)
	u.icon, _, _ = createIconFromResourceEx.Call(ptr(&b[0]), uintptr(len(b)), 1, 0x30000, 32, 32, 0)
	u.tray(trayAdd, name, "", "")
	return u, nil
}

// Run handles messages until Quit.
func (u *UI) Run() {
	var m msg
	for {
		// 0 is Quit, and -1 is an error that would repeat forever.
		if r, _, _ := getMessage.Call(ptr(&m), 0, 0, 0); int32(r) <= 0 {
			break
		}
		dispatchMessage.Call(ptr(&m))
	}
	u.overlay.hold = false
	u.overlay.hide("StarArrival was closed")
	u.overlay.unmap()
	u.tray(trayDelete, "", "", "")
}

// Quit ends Run.
func (u *UI) Quit() { u.do(func() { postQuitMessage.Call(0) }) }

// Status sets what the tray icon says when the mouse is on it.
func (u *UI) Status(s string) { u.do(func() { u.tray(trayModify, u.name+": "+s, "", "") }) }

// Notify shows a notification.
func (u *UI) Notify(heading, text string) {
	u.do(func() { u.tray(trayModify, "", heading, text) })
}

// Listen turns the replay keys on or off.
func (u *UI) Listen(on bool) {
	u.do(func() {
		if on {
			setTimer.Call(u.hwnd, timerKeys, 30, 0)
		} else {
			killTimer.Call(u.hwnd, timerKeys)
		}
	})
}

// Hold keeps the overlay in place between titles, for a recording program.
func (u *UI) Hold(on bool) {
	u.do(func() {
		u.overlay.hide("recording was switched on or off")
		u.overlay.hold = on
		u.overlay.rest()
		if on {
			setTimer.Call(u.hwnd, timerRest, 500, 0)
		} else {
			killTimer.Call(u.hwnd, timerRest)
		}
	})
}

// Arrive implements app.Screen.
func (u *UI) Arrive(t title.Title) { u.show(t, arrived) }

// ReplayTitle shows a title the player asked for.
func (u *UI) ReplayTitle(t title.Title) { u.show(t, asked) }

// Sample shows a title over the game, or over the desktop without it.
func (u *UI) Sample(t title.Title) { u.show(t, sample) }

// Interrupt implements app.Screen.
func (u *UI) Interrupt(why string) {
	u.do(func() {
		if u.overlay.kind == arrived {
			u.overlay.hide(why)
		}
	})
}

// Hide implements app.Screen.
func (u *UI) Hide() {
	u.do(func() {
		if u.overlay.kind != sample {
			u.overlay.hide("the connection to the game ended")
		}
	})
}

func (u *UI) show(t title.Title, k kind) {
	u.do(func() {
		style, volume := u.Style()
		u.overlay.show(t, k, style, volume)
		if u.overlay.showing {
			setTimer.Call(u.hwnd, timerDraw, uintptr(frameTime.Milliseconds()), 0)
		}
	})
}

// do runs f on the goroutine in Run.
func (u *UI) do(f func()) {
	u.mu.Lock()
	u.queue = append(u.queue, f)
	first := len(u.queue) == 1
	u.mu.Unlock()
	if first {
		postMessage.Call(u.hwnd, wmWork, 0, 0)
	}
}

func (u *UI) work() {
	u.mu.Lock()
	queue := u.queue
	u.queue = nil
	u.mu.Unlock()
	for _, f := range queue {
		f()
	}
}

func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	u := current
	if hwnd == u.hwnd && hwnd != 0 {
		switch uint32(message) {
		case wmWork:
			u.work()
			return 0
		case wmTimer:
			u.timer(wParam)
			return 0
		case wmTray:
			if e := uint32(lParam) & 0xffff; e == wmRButtonUp || e == wmLButtonUp {
				u.openMenu()
			}
			return 0
		case wmCommand:
			if i := int(wParam&0xffff) - 1; i >= 0 && i < len(u.actions) {
				u.actions[i]()
			}
			return 0
		case u.taskbarCreated:
			// Explorer restarted and forgot every icon.
			u.tray(trayAdd, u.name, "", "")
			return 0
		}
	}
	r, _, _ := defWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}

func (u *UI) timer(id uintptr) {
	switch id {
	case timerDraw:
		u.overlay.tick()
		u.picture()
		if !u.overlay.showing {
			killTimer.Call(u.hwnd, timerDraw)
		}
	case timerRest:
		u.overlay.rest()
	case timerKeys:
		// Polled, because the game can keep a registered hotkey from
		// arriving. Only this one chord is read, and only in the game.
		const ctrl, alt, f8 = 0x11, 0x12, 0x77
		held := down(f8) && down(ctrl) && down(alt)
		if held && !u.held {
			hwnd, _, _ := getForegroundWindow.Call()
			if _, ok := gameWindow(hwnd); ok {
				u.Replay()
			}
		}
		u.held = held
	}
}

// picture takes the picture of a title when it is time.
func (u *UI) picture() {
	o := &u.overlay
	if !o.showing || o.pictured || !o.script.Settled(time.Since(o.start)) {
		return
	}
	o.pictured = true
	if !u.Pictures() {
		return
	}
	img, err := picture(o.game)
	// Compressing it takes long enough to stall the drawing.
	go u.Picture(o.title, img, err)
}

func down(key uintptr) bool {
	s, _, _ := getAsyncKeyState.Call(key)
	return s&0x8000 != 0
}

const (
	trayAdd    = 0
	trayModify = 1
	trayDelete = 2
)

// tray changes the icon. Empty strings leave their part as it is.
func (u *UI) tray(action uintptr, tip, heading, text string) {
	d := notifyIconData{hwnd: u.hwnd, id: 1, callbackMessage: wmTray, icon: u.icon}
	d.size = uint32(unsafe.Sizeof(d))
	const message, icon, showTip, info = 1, 2, 4, 0x10
	d.flags = message | icon
	if tip != "" {
		d.flags |= showTip
		put(d.tip[:], tip)
	}
	if text != "" {
		d.flags |= info
		put(d.infoTitle[:], heading)
		put(d.info[:], text)
	}
	shellNotifyIcon.Call(action, ptr(&d))
}

func (u *UI) openMenu() {
	u.actions = nil
	menu := u.build(u.Menu())
	defer destroyMenu.Call(menu)
	var at point
	getCursorPos.Call(ptr(&at))
	// Without this the menu stays open when the player clicks elsewhere.
	setForegroundWindow.Call(u.hwnd)
	const bottomAlign = 0x20
	trackPopupMenu.Call(menu, bottomAlign, uintptr(at.x), uintptr(at.y), 0, u.hwnd, 0)
}

func (u *UI) build(items []Item) uintptr {
	const grayed, checked, submenu, separator = 1, 8, 0x10, 0x800
	menu, _, _ := createPopupMenu.Call()
	for _, it := range items {
		var flags, id uintptr
		switch {
		case it.Text == "":
			flags = separator
		case it.Sub != nil:
			flags, id = submenu, u.build(it.Sub)
		case it.Do == nil:
			flags = grayed
		default:
			u.actions = append(u.actions, it.Do)
			id = uintptr(len(u.actions))
		}
		if it.Checked {
			flags |= checked
		}
		appendMenu.Call(menu, flags, id, ptr(utf16(it.Text)))
	}
	return menu
}

// Clipboard returns the text on the clipboard.
func (u *UI) Clipboard() (string, error) {
	if ok, _, err := openClipboard.Call(u.hwnd); ok == 0 {
		return "", err
	}
	defer closeClipboard.Call()
	const unicodeText = 13
	h, _, _ := getClipboardData.Call(unicodeText)
	if h == 0 {
		return "", errors.New("there is no text on the clipboard")
	}
	p, _, err := globalLock.Call(h)
	if p == 0 {
		return "", err
	}
	defer globalUnlock.Call(h)
	return windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&p))), nil
}

// iconPNG draws the tray icon: a four-pointed star over a horizon.
func iconPNG(n int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	const sub = 4 // samples per pixel, each way
	for y := range n {
		for x := range n {
			var star, disc float64
			for i := range sub * sub {
				px := (float64(x) + (float64(i%sub)+.5)/sub) / float64(n)
				py := (float64(y) + (float64(i/sub)+.5)/sub) / float64(n)
				if math.Hypot(px-.5, py-.5) < .49 {
					disc++
				}
				dx, dy := math.Abs(px-.5), math.Abs(py-.44)
				if math.Sqrt(dx)+math.Sqrt(dy) < .6 || py > .78 && math.Hypot(px-.5, py-.5) < .42 {
					star++
				}
			}
			star, disc = star/(sub*sub), disc/(sub*sub)
			mix := func(a, b float64) uint8 { return uint8(a + (b-a)*star) }
			img.SetNRGBA(x, y, color.NRGBA{mix(16, 255), mix(40, 214), mix(58, 150), uint8(disc * 255)})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err) // a buffer does not fail
	}
	return b.Bytes()
}
