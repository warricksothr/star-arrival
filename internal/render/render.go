// Package render draws titles.
package render

import (
	_ "embed"
	"image"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/warricksothr/star-arrival/internal/title"
)

//go:embed fonts/Jura-Light.ttf
var lightTTF []byte

//go:embed fonts/Jura-Regular.ttf
var regularTTF []byte

var light, regular = mustParse(lightTTF), mustParse(regularTTF)

func mustParse(ttf []byte) *opentype.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err) // the fonts are compiled in
	}
	return f
}

type rgb struct{ r, g, b uint32 }

var (
	ink   = rgb{244, 246, 243}
	shade = rgb{6, 14, 19}
)

// Scene is one title laid out for a game window. It draws into a buffer of
// premultiplied BGRA pixels, top row first, which is what Windows composes.
type Scene struct {
	// Bounds is the part of the game window the scene covers, relative to the
	// window's top left corner.
	Bounds image.Rectangle

	shade         []uint8 // opacity per pixel
	name, context *line
	last          title.Look
	drawn         bool
}

// Style is how the player wants titles.
type Style struct {
	Size   float64 // of the text, with 1 as normal
	Height float64 // of the text above the bottom, as a part of the window's
}

// New lays out a title. A whole scene covers the game window exactly, rather
// than only the part it draws on.
func New(game image.Point, t title.Title, style Style, whole bool) *Scene {
	w, h := float64(game.X), float64(game.Y)
	unit := max(min(w*.0235, h*.042)*style.Size, 8)
	left, up := int(w*.055), int(h*style.Height) // of the text, from the corner
	width := int(w*.92) - left
	s := &Scene{
		context: layout(regular, t.Context(), unit*.41, .17, 1.4, width),
		name:    layout(light, t.Name, unit, .2, 1.15, width),
	}
	gap := 0
	if s.context.height > 0 {
		gap = int(unit * .41 * .55)
	}
	right := left + max(s.name.width(), s.context.width())
	block := s.context.height + gap + s.name.height

	// The shade is centered on the text at the left edge of the window. It
	// reaches past the text by enough to be dark behind all of it, and no
	// further, because the game's own displays are close by.
	rx, ry := min(float64(right)/.62, w*.92), float64(block)*1.5
	middle := game.Y - up - block/2
	reach := max(int(ry), block/2+s.name.pad)
	s.Bounds = image.Rect(0, middle-reach, max(int(rx), right+s.name.pad), middle+reach).Intersect(image.Rectangle{Max: game})
	if whole {
		s.Bounds = image.Rectangle{Max: game}
	}
	s.shade = shadeMask(s.Bounds.Dx(), s.Bounds.Dy(), middle-s.Bounds.Min.Y, rx, ry)
	bottom := game.Y - up - s.Bounds.Min.Y
	s.context.at = image.Pt(left, bottom-s.context.height)
	s.name.at = image.Pt(left, s.context.at.Y-gap-s.name.height)
	return s
}

// Draw paints a look into pix, which holds Bounds.Dx()*Bounds.Dy() pixels of
// 4 bytes and must keep its contents between calls. It does not apply
// Look.All, which Windows can apply without a redraw. It reports whether it
// changed anything.
func (s *Scene) Draw(pix []byte, l title.Look) bool {
	l.All = 1
	if s.drawn && l == s.last {
		return false
	}
	full := image.Rect(0, 0, s.Bounds.Dx(), s.Bounds.Dy())
	area := s.name.box().Union(s.context.box()).Intersect(full)
	if !s.drawn || l.Shade != s.last.Shade {
		area = full
	}
	s.last, s.drawn = l, true

	opacity := uint32(math.Round(l.Shade * 255))
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := y * full.Dx()
		for x := area.Min.X; x < area.Max.X; x++ {
			a := uint32(s.shade[row+x]) * opacity / 255
			p := pix[(row+x)*4:][:4:4]
			p[0], p[1], p[2], p[3] = uint8(shade.b*a/255), uint8(shade.g*a/255), uint8(shade.r*a/255), uint8(a)
		}
	}
	onName := l.Context == 0
	s.name.draw(pix, full, l.Name, l.Text, l.Caret && onName)
	s.context.draw(pix, full, l.Context, l.Text, l.Caret && !onName)
	return true
}

// shadeMask darkens half an ellipse with the given radii, from the left edge at
// the given height, just enough to read white text over snow.
func shadeMask(w, h, middle int, rx, ry float64) []uint8 {
	stops := [...][2]float64{{0, .82}, {.35, .7}, {.6, .4}, {.82, .13}, {1, 0}}
	m := make([]uint8, w*h)
	for y := range h {
		dy := (float64(y-middle) + .5) / ry
		for x := range w {
			dx := (float64(x) + .5) / rx
			d := math.Sqrt(dx*dx + dy*dy)
			for i := 1; i < len(stops); i++ {
				if a, b := stops[i-1], stops[i]; d < b[0] {
					m[y*w+x] = uint8(math.Round(255 * (a[1] + (b[1]-a[1])*(d-a[0])/(b[0]-a[0]))))
					break
				}
			}
		}
	}
	return m
}

// line is a run of text, wrapped if it must be, drawn in advance.
type line struct {
	at     image.Point // of the text's top left corner in the scene
	height int

	pad       int // around the masks, for the shadow
	w, h      int // of the masks
	text      []uint8
	shadow    []uint8
	chars     []char
	em        float64
	rowHeight float64
	ascent    float64 // from the top of a row to its baseline
}

type char struct {
	row int
	end float64 // where the next character starts
}

func layout(f *opentype.Font, s string, size, spacing, leading float64, width int) *line {
	l := &line{em: size, rowHeight: size * leading, pad: int(size*.6) + 2}
	if s == "" {
		return l
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err) // only for a size that is not positive
	}
	defer face.Close()
	m := face.Metrics()
	asc, desc := float64(m.Ascent)/64, float64(m.Descent)/64
	l.ascent = (l.rowHeight-asc-desc)/2 + asc

	starts := l.wrap(face, []rune(s), size*spacing, float64(width))
	rows := l.chars[len(l.chars)-1].row + 1
	l.height = int(math.Ceil(float64(rows) * l.rowHeight))
	l.w, l.h = width+2*l.pad, l.height+2*l.pad

	mask := image.NewAlpha(image.Rect(0, 0, l.w, l.h))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: face}
	for i, r := range []rune(s) {
		base := float64(l.pad) + float64(l.chars[i].row)*l.rowHeight + l.ascent
		d.Dot = fixed.Point26_6{X: fixed.Int26_6((float64(l.pad) + starts[i]) * 64), Y: fixed.Int26_6(math.Round(base) * 64)}
		d.DrawString(string(r))
	}
	l.text = mask.Pix
	// A tight shadow outlines the letters and a wide one lifts them off the
	// scene.
	tight, wide := blur(l.text, l.w, l.h, int(size*.04)+1), blur(l.text, l.w, l.h, int(size*.16)+1)
	l.shadow = make([]uint8, len(l.text))
	for i := range l.shadow {
		a, b := min(float64(tight[i])/255*1.3, 1)*.75, min(float64(wide[i])/255*1.6, 1)*.6
		l.shadow[i] = uint8(255 * (1 - (1-a)*(1-b)))
	}
	return l
}

// wrap places each character and returns where each one starts. A row breaks
// at a space, and a word too long for a row runs past its end.
func (l *line) wrap(face font.Face, s []rune, spacing, width float64) []float64 {
	starts := make([]float64, len(s))
	l.chars = make([]char, len(s))
	x, row, word := 0.0, 0, 0
	for i, r := range s {
		if i > 0 && s[i-1] == ' ' {
			word = i
		}
		if i > word {
			x += float64(face.Kern(s[i-1], r)) / 64
		}
		adv, _ := face.GlyphAdvance(r)
		starts[i] = x
		x += float64(adv)/64 + spacing
		if r != ' ' && x-spacing > width && starts[word] > 0 {
			back := starts[word]
			row++
			for j := word; j <= i; j++ {
				starts[j] -= back
				l.chars[j].row, l.chars[j].end = row, l.chars[j].end-back
			}
			x -= back
		}
		l.chars[i] = char{row: row, end: x}
	}
	return starts
}

// width is how far the text reaches.
func (l *line) width() int {
	var w float64
	for _, c := range l.chars {
		w = max(w, c.end)
	}
	return int(math.Ceil(w))
}

func (l *line) box() image.Rectangle {
	if l.text == nil {
		return image.Rectangle{}
	}
	return image.Rect(0, 0, l.w, l.h).Add(l.at).Sub(image.Pt(l.pad, l.pad))
}

// draw paints the first n characters.
func (l *line) draw(pix []byte, full image.Rectangle, n int, opacity float64, caret bool) {
	if l.text == nil || n == 0 {
		return
	}
	last := l.chars[n-1]
	box := l.box()
	op := uint32(math.Round(opacity * 255))
	for y := max(box.Min.Y, 0); y < min(box.Max.Y, full.Max.Y); y++ {
		my := y - box.Min.Y
		row := int(math.Floor((float64(my-l.pad) + .5) / l.rowHeight))
		end := box.Max.X
		if row > last.row && last.row < l.chars[len(l.chars)-1].row {
			break
		}
		if row >= last.row && n < len(l.chars) {
			end = l.at.X + int(last.end)
		}
		for x := max(box.Min.X, 0); x < min(end, full.Max.X); x++ {
			i := my*l.w + x - box.Min.X
			t, s := uint32(l.text[i]), uint32(l.shadow[i])
			if t|s == 0 {
				continue
			}
			p := pix[(y*full.Dx()+x)*4:][:4:4]
			over(p, rgb{}, s*op/255)
			over(p, ink, t*op/255)
		}
	}
	if caret {
		x := float64(l.at.X) + last.end
		base := float64(l.at.Y) + float64(last.row)*l.rowHeight + l.ascent
		block := image.Rect(int(x), int(base-l.em*.74), int(x+l.em*.5), int(base+l.em*.06)).Intersect(full)
		for y := block.Min.Y; y < block.Max.Y; y++ {
			for x := block.Min.X; x < block.Max.X; x++ {
				over(pix[(y*full.Dx()+x)*4:][:4:4], ink, op)
			}
		}
	}
}

// over composes a color of opacity a onto a premultiplied BGRA pixel.
func over(p []byte, c rgb, a uint32) {
	rest := 255 - a
	p[0] = uint8((c.b*a + uint32(p[0])*rest + 127) / 255)
	p[1] = uint8((c.g*a + uint32(p[1])*rest + 127) / 255)
	p[2] = uint8((c.r*a + uint32(p[2])*rest + 127) / 255)
	p[3] = uint8((255*a + uint32(p[3])*rest + 127) / 255)
}

// blur is three box blurs, which is close to a Gaussian.
func blur(src []uint8, w, h, r int) []uint8 {
	a, b := append([]uint8(nil), src...), make([]uint8, len(src))
	for range 3 {
		boxBlur(a, b, w, h, 1, w, r)
		boxBlur(b, a, h, w, w, 1, r)
	}
	return a
}

// boxBlur averages runs of n pixels that are step apart, on each of m lines
// that are stride apart.
func boxBlur(src, dst []uint8, n, m, step, stride, r int) {
	size := uint32(2*r + 1)
	for j := range m {
		var sum uint32
		at := func(i int) uint32 {
			if i < 0 || i >= n {
				return 0
			}
			return uint32(src[j*stride+i*step])
		}
		for i := -r; i < r; i++ {
			sum += at(i)
		}
		for i := range n {
			sum += at(i + r)
			dst[j*stride+i*step] = uint8(sum / size)
			sum -= at(i - r)
		}
	}
}
