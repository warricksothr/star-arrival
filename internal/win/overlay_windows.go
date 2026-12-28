package win

import (
	"image"
	"regexp"
	"time"
	"unsafe"

	"github.com/warricksothr/star-arrival/internal/render"
	"github.com/warricksothr/star-arrival/internal/sound"
	"github.com/warricksothr/star-arrival/internal/title"
)

const (
	frameTime = 16 * time.Millisecond
	// How often to check that the game is still in front, and where it is.
	followTime = 100 * time.Millisecond
)

// kind is why a title is showing.
type kind int

const (
	arrived kind = iota // over the game; telemetry can interrupt it
	asked               // over the game; the player asked for it
	sample              // over the game or the desktop, to try the settings
)

// overlay is the window that draws over the game. It ignores the mouse, never
// takes focus and is hidden between titles.
type overlay struct {
	hwnd uintptr
	dc   uintptr // holds the bitmap being shown

	bitmap, old uintptr
	pix         []byte // the bitmap's pixels, in memory Windows owns

	showing  bool
	kind     kind
	title    title.Title
	script   title.Script
	size     float64
	start    time.Time
	followed time.Time
	game     image.Rectangle
	scene    *render.Scene
	alpha    byte
}

func (o *overlay) show(t title.Title, k kind, size, volume float64) {
	o.hide()
	game, ok := o.place(k)
	if !ok {
		return
	}
	o.title, o.script, o.kind, o.size = t, t.Script(), k, size
	if !o.fit(game) {
		return
	}
	wav := sound.Typing(o.script, volume)
	o.start = time.Now()
	o.followed = o.start
	o.showing = true
	play(wav)
	o.tick()
	const topmost, noActivate, showWindow = ^uintptr(0), 0x10, 0x40
	const noSize, noMove = 1, 2
	setWindowPos.Call(o.hwnd, topmost, 0, 0, 0, 0, noActivate|showWindow|noSize|noMove)
}

// place returns where a title of this kind belongs now.
func (o *overlay) place(k kind) (image.Rectangle, bool) {
	hwnd, _, _ := getForegroundWindow.Call()
	if game, ok := gameWindow(hwnd); ok {
		return game, true
	}
	if k != sample {
		return image.Rectangle{}, false
	}
	w, _, _ := getSystemMetrics.Call(0)
	h, _, _ := getSystemMetrics.Call(1)
	return image.Rect(0, 0, int(w), int(h)), true
}

// fit lays the title out for a game window and makes a bitmap for it.
func (o *overlay) fit(game image.Rectangle) bool {
	o.release()
	o.scene = render.New(game.Size(), o.title, o.size)
	b := o.scene.Bounds
	h := bitmapInfoHeader{width: int32(b.Dx()), height: -int32(b.Dy()), planes: 1, bitCount: 32}
	h.size = uint32(unsafe.Sizeof(h))
	var bits unsafe.Pointer
	bitmap, _, _ := createDIBSection.Call(o.dc, ptr(&h), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return false
	}
	o.bitmap = bitmap
	o.old, _, _ = selectObject.Call(o.dc, bitmap)
	o.pix = unsafe.Slice((*byte)(bits), b.Dx()*b.Dy()*4)
	o.game = game
	return true
}

func (o *overlay) release() {
	if o.bitmap != 0 {
		selectObject.Call(o.dc, o.old)
		deleteObject.Call(o.bitmap)
	}
	o.bitmap, o.pix, o.scene = 0, nil, nil
}

// tick draws the title as it should look now.
func (o *overlay) tick() {
	if !o.showing {
		return
	}
	now := time.Now()
	if now.Sub(o.followed) >= followTime {
		o.followed = now
		game, ok := o.place(o.kind)
		if !ok || game != o.game && !o.fit(game) {
			o.hide()
			return
		}
	}
	look, ok := o.script.At(now.Sub(o.start))
	if !ok {
		o.hide()
		return
	}
	alpha := byte(look.All * 255)
	blend := blendFunction{alpha: alpha, format: 1} // the pixels carry their own alpha too
	const useAlpha = 2
	if o.scene.Draw(o.pix, look) {
		gdiFlush.Call()
		b := o.scene.Bounds
		at := point{int32(o.game.Min.X + b.Min.X), int32(o.game.Min.Y + b.Min.Y)}
		dim, from := size{int32(b.Dx()), int32(b.Dy())}, point{}
		updateLayeredWindow.Call(o.hwnd, 0, ptr(&at), ptr(&dim), o.dc, ptr(&from), 0, ptr(&blend), useAlpha)
	} else if alpha != o.alpha {
		updateLayeredWindow.Call(o.hwnd, 0, 0, 0, 0, 0, 0, ptr(&blend), useAlpha)
	}
	o.alpha = alpha
}

func (o *overlay) hide() {
	if !o.showing {
		return
	}
	o.showing = false
	showWindow.Call(o.hwnd, 0)
	play(nil)
	o.release()
}

var gameTitle = regexp.MustCompile(`(?i)^Star Citizen\b`)

// gameWindow returns where the game draws on the screen, if hwnd is the game.
func gameWindow(hwnd uintptr) (image.Rectangle, bool) {
	if hwnd == 0 || textOf(getClassName, hwnd) != "CryENGINE" || !gameTitle.MatchString(textOf(getWindowText, hwnd)) {
		return image.Rectangle{}, false
	}
	var r rect
	var origin point
	if ok, _, _ := getClientRect.Call(hwnd, ptr(&r)); ok == 0 {
		return image.Rectangle{}, false
	}
	if ok, _, _ := clientToScreen.Call(hwnd, ptr(&origin)); ok == 0 {
		return image.Rectangle{}, false
	}
	b := image.Rect(0, 0, int(r.right), int(r.bottom)).Add(image.Pt(int(origin.x), int(origin.y)))
	return b, !b.Empty()
}

// playing keeps the sound in memory while Windows reads it.
var playing []byte

// play starts a WAV file and returns. It stops the one before. Nil only stops.
func play(wav []byte) {
	const async, noDefault, memory = 1, 2, 4
	playSound.Call(0, 0, 0)
	playing = wav
	if wav != nil {
		playSound.Call(ptr(&wav[0]), 0, async|noDefault|memory)
	}
}
