// Package title decides what a title says and how it types itself out.
package title

import (
	"slices"
	"time"

	"github.com/warricksothr/sctel/arrival"
)

// The pacing of a title.
const (
	nameKey    = 95 * time.Millisecond
	contextKey = 60 * time.Millisecond
	levelPause = 700 * time.Millisecond // before each level of the second line
	flicker    = 500 * time.Millisecond
	hold       = 4500 * time.Millisecond // fully typed, before it fades
	fadeOut    = 1300 * time.Millisecond
	fadeIn     = 600 * time.Millisecond // of the shade behind the text
)

// Title is a place and the places around it, nearest first.
type Title struct {
	Name   string
	Levels []string
}

// Of returns the title for the place a path leads to.
func Of(path arrival.Path) Title {
	t := Title{Name: path.Here().Name}
	for _, p := range path.Around() {
		t.Levels = append(t.Levels, p.Name)
	}
	return t
}

// Context is the second line.
func (t Title) Context() string {
	var s string
	for i, l := range t.Levels {
		if i > 0 {
			s += ", "
		}
		s += l
	}
	return s
}

// Key is one character being typed.
type Key struct {
	At    time.Duration
	Char  rune
	Quiet bool // on the second line
}

// Script is the timing of one title.
type Script struct {
	Keys  []Key
	names int
	typed time.Duration // when typing is over
}

// Script lays out when each character appears.
func (t Title) Script() Script {
	var s Script
	for _, c := range t.Name {
		s.Keys = append(s.Keys, Key{At: s.typed, Char: c})
		s.typed += nameKey
	}
	s.names = len(s.Keys)
	for i, level := range t.Levels {
		if i < len(t.Levels)-1 {
			level += ", "
		}
		s.typed += levelPause
		for _, c := range level {
			s.Keys = append(s.Keys, Key{At: s.typed, Char: c, Quiet: true})
			s.typed += contextKey
		}
	}
	return s
}

// Settled reports whether a title has finished typing and flickering, and has
// been on the screen for a moment since.
func (s Script) Settled(at time.Duration) bool { return at >= s.typed+flicker+200*time.Millisecond }

// Look is what a title looks like at one moment. Two equal Looks draw the
// same picture.
type Look struct {
	Name, Context int     // characters typed so far on each line
	Caret         bool    // at the end of the line being typed
	Text, Shade   float64 // opacity of the text and of the shade behind it
	All           float64 // opacity of everything, over the other two
}

// Still is a finished title.
func (s Script) Still() Look {
	return Look{Name: s.names, Context: len(s.Keys) - s.names, Text: 1, Shade: 1, All: 1}
}

// At returns the look at a time since the title began, and false once it is
// over.
func (s Script) At(at time.Duration) (Look, bool) {
	l := s.Still()
	// Sixteen steps are too fine to see, and spare redrawing the shade.
	l.Shade = min(1, float64(at*16/fadeIn)/16)
	if at < s.typed {
		n, exact := slices.BinarySearchFunc(s.Keys, at, func(k Key, at time.Duration) int { return int(k.At - at) })
		if exact {
			n++
		}
		l.Name, l.Context, l.Caret = min(n, s.names), max(n-s.names, 0), true
		return l, true
	}
	at -= s.typed
	if at < flicker {
		l.Text = flickerAt(float64(at) / float64(flicker))
	}
	if at > hold {
		f := float64(at-hold) / float64(fadeOut)
		l.All = 1 - f*f
	}
	return l, at < hold+fadeOut
}

func flickerAt(f float64) float64 {
	switch {
	case f < .12:
		return .35
	case f < .22:
		return 1
	case f < .30:
		return .5
	case f < .58:
		return 1
	case f < .66:
		return .75
	}
	return 1
}
