package render

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/warricksothr/star-arrival/internal/title"
)

var normal = Style{Size: 1, Height: .1}

var babbage = title.Title{Name: "New Babbage", Levels: []string{"microTech", "Stanton System"}}

func draw(s *Scene, l title.Look) []byte {
	pix := make([]byte, s.Bounds.Dx()*s.Bounds.Dy()*4)
	s.Draw(pix, l)
	return pix
}

// whiteBounds returns the bounds of nearly white pixels.
func whiteBounds(s *Scene, pix []byte) image.Rectangle {
	var r image.Rectangle
	for i := 0; i < len(pix); i += 4 {
		if pix[i] > 200 {
			x, y := i/4%s.Bounds.Dx(), i/4/s.Bounds.Dx()
			r = r.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	return r
}

func TestPlacement(t *testing.T) {
	for _, game := range []image.Point{{1920, 1080}, {3440, 1440}, {1280, 720}} {
		s := New(game, babbage, normal, false)
		b := whiteBounds(s, draw(s, babbage.Script().Still())).Add(s.Bounds.Min)
		left, bottom := float64(b.Min.X)/float64(game.X), 1-float64(b.Max.Y)/float64(game.Y)
		if left < .05 || left > .065 || bottom < .095 || bottom > .125 {
			t.Errorf("%v: text starts %.3f in and %.3f up", game, left, bottom)
		}
	}
}

// Premultiplied colors never exceed their alpha. Windows shows garbage when
// they do.
func TestPremultiplied(t *testing.T) {
	s := New(image.Pt(1280, 720), babbage, normal, false)
	l := babbage.Script().Still()
	l.Text, l.Shade, l.Caret = .5, .5, true
	pix := draw(s, l)
	for i := 0; i < len(pix); i += 4 {
		if a := pix[i+3]; pix[i] > a || pix[i+1] > a || pix[i+2] > a {
			t.Fatalf("pixel %d is %v", i/4, pix[i:i+4])
		}
	}
}

// Redrawing only what changed must give the same picture as starting fresh.
func TestIncrementalDraw(t *testing.T) {
	script := babbage.Script()
	s := New(image.Pt(1280, 720), babbage, normal, false)
	pix := make([]byte, s.Bounds.Dx()*s.Bounds.Dy()*4)
	for _, k := range script.Keys {
		l, _ := script.At(k.At)
		s.Draw(pix, l)
		if s.Draw(pix, l) {
			t.Fatal("drew the same look twice")
		}
	}
	l, _ := script.At(script.Keys[len(script.Keys)-1].At)
	if string(pix) != string(draw(New(image.Pt(1280, 720), babbage, normal, false), l)) {
		t.Error("the pictures differ")
	}
}

// A recording lines the scene up with the game by its size, so a whole scene
// must put the same picture in the same place.
func TestWholeScene(t *testing.T) {
	game := image.Pt(1280, 720)
	l := babbage.Script().Still()
	part, whole := New(game, babbage, normal, false), New(game, babbage, normal, true)
	if whole.Bounds != (image.Rectangle{Max: game}) {
		t.Fatalf("covers %v", whole.Bounds)
	}
	a, b := draw(part, l), draw(whole, l)
	for y := range game.Y {
		for x := range game.X {
			var want [4]byte
			if p := image.Pt(x, y).Sub(part.Bounds.Min); image.Pt(x, y).In(part.Bounds) {
				copy(want[:], a[(p.Y*part.Bounds.Dx()+p.X)*4:])
			}
			if got := [4]byte(b[(y*game.X+x)*4:]); got != want {
				t.Fatalf("at %d,%d: %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestLongNamesWrapAndStayInside(t *testing.T) {
	long := title.Title{Name: "Dupree Industrial Manufacturing Facility at the Far End of Hurston", Levels: []string{"Hurston", "Stanton System"}}
	s := New(image.Pt(1280, 720), long, Style{Size: 2.5, Height: .28}, false)
	if last := s.name.chars[len(s.name.chars)-1]; last.row == 0 {
		t.Error("did not wrap")
	}
	b := whiteBounds(s, draw(s, long.Script().Still())).Add(s.Bounds.Min)
	if b.Min.Y < 5 || b.Max.X > 1280-5 || b.Max.Y > 720*3/4 {
		t.Errorf("text runs off: %v in %v", b, s.Bounds.Size())
	}
}

// Set SAMPLE to a folder to look at the result.
func TestSample(t *testing.T) {
	dir := os.Getenv("SAMPLE")
	if dir == "" {
		t.Skip("SAMPLE is not set")
	}
	game := image.Pt(1920, 1080)
	script := babbage.Script()
	mid, _ := script.At(script.Keys[17].At)
	for name, l := range map[string]title.Look{"typing": mid, "done": script.Still()} {
		s := New(game, babbage, normal, false)
		pix := draw(s, l)
		img := image.NewRGBA(image.Rectangle{Max: game})
		for y := range game.Y {
			for x := range game.X {
				c := color.RGBA{225, 231, 234, 255}
				if p := image.Pt(x, y); p.In(s.Bounds) {
					i := ((y-s.Bounds.Min.Y)*s.Bounds.Dx() + x) * 4
					rest := 255 - int(pix[i+3])
					c.R, c.G, c.B = pix[i+2]+uint8(225*rest/255), pix[i+1]+uint8(231*rest/255), pix[i]+uint8(234*rest/255)
				}
				img.SetRGBA(x, y, c)
			}
		}
		f, err := os.Create(dir + "/" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func BenchmarkKeyAt4K(b *testing.B) {
	s := New(image.Pt(3840, 2160), babbage, normal, false)
	pix := make([]byte, s.Bounds.Dx()*s.Bounds.Dy()*4)
	l := babbage.Script().Still()
	for i := range b.N {
		l.Name = 1 + i%10
		s.Draw(pix, l)
	}
}

func BenchmarkLayoutAt4K(b *testing.B) {
	for b.Loop() {
		New(image.Pt(3840, 2160), babbage, normal, false)
	}
}
