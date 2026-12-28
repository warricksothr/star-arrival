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

// overlay is the window that draws over the game. It ignores the mouse and
// never takes focus. Between titles it is hidden, unless it is held for a
// recording.
//
// Recording programs find a window by its title, cannot attach to a hidden one,
// and can be left with an old picture when it changes size. So a held overlay
// stays in place, transparent, and exactly covers the game.
type overlay struct {
	hwnd uintptr
	dc   uintptr // holds the bitmap being shown

	bitmap, old uintptr
	pix         []byte          // the bitmap's pixels, in memory Windows owns
	at          image.Rectangle // where the bitmap goes on the screen
	mapped      bool            // the window is on the screen, though maybe transparent
	hold        bool
	blanks      int // updates still to send after a title

	showing  bool
	kind     kind
	title    title.Title
	script   title.Script
	style    render.Style
	start    time.Time
	followed time.Time
	game     image.Rectangle
	scene    *render.Scene
	alpha    byte
	pictured bool             // or tried
	cut      func(why string) // called when a title ends too soon for a picture
}

func (o *overlay) show(t title.Title, k kind, style render.Style, volume float64) {
	o.hide("another title began")
	game, ok := o.place(k)
	if !ok {
		return
	}
	o.title, o.script, o.kind, o.style = t, t.Script(), k, style
	if !o.fit(game) {
		return
	}
	wav := sound.Typing(o.script, volume)
	o.start = time.Now()
	o.followed = o.start
	o.showing = true
	o.pictured = false
	play(wav)
	o.tick()
	o.raise()
}

// raise puts the window on the screen, over the game.
func (o *overlay) raise() {
	const topmost, noActivate, showWindow = ^uintptr(0), 0x10, 0x40
	const noSize, noMove = 1, 2
	setWindowPos.Call(o.hwnd, topmost, 0, 0, 0, 0, noActivate|showWindow|noSize|noMove)
	o.mapped = true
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
	o.scene = render.New(game.Size(), o.title, o.style, o.hold)
	o.game = game
	return o.canvas(o.scene.Bounds.Add(game.Min))
}

// canvas makes a transparent bitmap for part of the screen.
func (o *overlay) canvas(at image.Rectangle) bool {
	if o.bitmap != 0 && at.Size() == o.at.Size() {
		o.at = at
		clear(o.pix)
		return true
	}
	o.release()
	h := bitmapInfoHeader{width: int32(at.Dx()), height: -int32(at.Dy()), planes: 1, bitCount: 32}
	h.size = uint32(unsafe.Sizeof(h))
	var bits unsafe.Pointer
	bitmap, _, _ := createDIBSection.Call(o.dc, ptr(&h), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return false
	}
	o.bitmap, o.at = bitmap, at
	o.old, _, _ = selectObject.Call(o.dc, bitmap)
	o.pix = unsafe.Slice((*byte)(bits), at.Dx()*at.Dy()*4)
	return true
}

func (o *overlay) release() {
	if o.bitmap != 0 {
		selectObject.Call(o.dc, o.old)
		deleteObject.Call(o.bitmap)
	}
	o.bitmap, o.pix = 0, nil
}

// present puts the bitmap on the screen.
func (o *overlay) present(alpha byte) {
	gdiFlush.Call()
	at := point{int32(o.at.Min.X), int32(o.at.Min.Y)}
	dim, from := size{int32(o.at.Dx()), int32(o.at.Dy())}, point{}
	const useAlpha = 2
	blend := blendFunction{alpha: alpha, format: 1} // the pixels carry their own alpha too
	updateLayeredWindow.Call(o.hwnd, 0, ptr(&at), ptr(&dim), o.dc, ptr(&from), 0, ptr(&blend), useAlpha)
}

// rest keeps a held overlay over the game between titles, and takes it away
// when the game is gone.
func (o *overlay) rest() {
	if o.showing {
		return
	}
	game, ok := findGame()
	if !o.hold || !ok {
		o.unmap()
		return
	}
	if o.mapped && o.at == game {
		// Wine can show the last trace of a fading title until there is
		// another update, and a recording would keep it.
		if o.blanks > 0 {
			o.blanks--
			o.present(255)
		}
		return
	}
	if o.canvas(game) {
		o.present(255)
		o.raise()
	}
}

func (o *overlay) unmap() {
	if o.mapped {
		showWindow.Call(o.hwnd, 0)
		o.mapped = false
	}
	o.release()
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
		if !ok {
			o.hide("the game was no longer in front")
			return
		}
		if game != o.game && !o.fit(game) {
			o.hide("the game window changed")
			return
		}
	}
	look, ok := o.script.At(now.Sub(o.start))
	if !ok {
		o.hide("it was over")
		return
	}
	alpha := byte(look.All * 255)
	if o.scene.Draw(o.pix, look) || alpha != o.alpha {
		o.present(alpha)
	}
	o.alpha = alpha
}

// hide ends a title. The reason is for the player, should it be too soon for a
// picture.
func (o *overlay) hide(why string) {
	if !o.showing {
		return
	}
	o.showing = false
	o.scene = nil
	if !o.pictured {
		o.cut(why)
	}
	play(nil)
	if !o.hold {
		o.unmap()
		return
	}
	clear(o.pix)
	o.present(255)
	o.blanks = 2
	o.rest()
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

// findGame returns where the game draws, whether or not it is in front.
func findGame() (image.Rectangle, bool) {
	class := utf16("CryENGINE")
	for hwnd := uintptr(0); ; {
		hwnd, _, _ = findWindowEx.Call(0, hwnd, ptr(class), 0)
		if hwnd == 0 {
			return image.Rectangle{}, false
		}
		visible, _, _ := isWindowVisible.Call(hwnd)
		minimized, _, _ := isIconic.Call(hwnd)
		if visible != 0 && minimized == 0 {
			if game, ok := gameWindow(hwnd); ok {
				return game, true
			}
		}
	}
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
