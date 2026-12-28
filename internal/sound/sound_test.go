package sound

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/warricksothr/star-arrival/internal/title"
)

func peak(wav []byte, from time.Duration) (p int) {
	for i := range samples(40 * time.Millisecond) {
		v := int(int16(binary.LittleEndian.Uint16(wav[44+2*(samples(from)+i):])))
		p = max(p, v, -v)
	}
	return p
}

func TestTyping(t *testing.T) {
	s := title.Title{Name: "Ab C", Levels: []string{"Dé"}}.Script()
	wav := Typing(s, .35)
	if string(wav[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(wav[40:])) != len(wav)-44 {
		t.Fatalf("not a WAV file: %q", wav[:44])
	}
	for _, k := range s.Keys {
		p := peak(wav, k.At)
		switch {
		case k.Char == ' ' && p > 60:
			t.Errorf("the space at %s is audible: %d", k.At, p)
		case k.Char != ' ' && p < 300:
			t.Errorf("%c at %s is silent: %d", k.Char, k.At, p)
		case p > 30000:
			t.Errorf("%c at %s clips: %d", k.Char, k.At, p)
		}
	}
	if first, second := peak(wav, 0), peak(wav, s.Keys[4].At); second >= first {
		t.Errorf("the second line (%d) is not softer than the first (%d)", second, first)
	}
	if Typing(s, 0) != nil || Typing(title.Title{}.Script(), 1) != nil {
		t.Error("made a sound out of nothing")
	}
}
