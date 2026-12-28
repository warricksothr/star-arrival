package title

import (
	"slices"
	"testing"
	"time"

	"github.com/warricksothr/sctel/arrival"
)

func TestOf(t *testing.T) {
	got := Of(arrival.Path{{ID: "StantonSolarSystem", Name: "Stanton System"}, {ID: "StantonStar", Name: "Stanton"},
		{ID: "Stanton4", Name: "microTech"}, {ID: "Stanton4_NewBabbage", Name: "New Babbage"}})
	if got.Name != "New Babbage" || got.Context() != "microTech, Stanton System" {
		t.Errorf("got %q over %q", got.Name, got.Context())
	}
	if alone := Of(arrival.Path{{ID: "StantonSolarSystem", Name: "Stanton System"}}); alone.Context() != "" {
		t.Errorf("a system is inside %q", alone.Context())
	}
}

func TestScript(t *testing.T) {
	s := Title{Name: "Ab", Levels: []string{"Cé", "D"}}.Script()
	var at []int
	var typed string
	for _, k := range s.Keys {
		at = append(at, int(k.At.Milliseconds()))
		typed += string(k.Char)
	}
	// 95 ms a key on the first line, then a pause before each level.
	if want := []int{0, 95, 890, 950, 1010, 1070, 1830}; !slices.Equal(at, want) || typed != "AbCé, D" {
		t.Fatalf("typed %q at %v, want %v", typed, at, want)
	}
	for _, c := range []struct {
		ms, name, context int
		caret             bool
	}{{0, 1, 0, true}, {94, 1, 0, true}, {95, 2, 0, true}, {889, 2, 0, true}, {890, 2, 1, true}, {1829, 2, 4, true}, {1830, 2, 5, true}, {1890, 2, 5, false}} {
		l, ok := s.At(time.Duration(c.ms) * time.Millisecond)
		if !ok || l.Name != c.name || l.Context != c.context || l.Caret != c.caret {
			t.Errorf("at %d ms: %+v, %v", c.ms, l, ok)
		}
	}
}

func TestScriptEnds(t *testing.T) {
	s := Title{Name: "Yela"}.Script()
	if l, ok := s.At(s.typed + time.Second); !ok || l != s.Still() {
		t.Errorf("while it holds: %+v, %v", l, ok)
	}
	if l, ok := s.At(s.typed + hold + fadeOut/2); !ok || l.All >= 1 || l.All <= 0 {
		t.Errorf("while it fades: %+v, %v", l, ok)
	}
	if _, ok := s.At(s.typed + hold + fadeOut); ok {
		t.Error("never ended")
	}
}
