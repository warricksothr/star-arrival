// Package sound synthesizes the typing of a title.
package sound

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"time"

	"github.com/warricksothr/star-arrival/internal/title"
)

const (
	rate     = 44100
	loudness = 1.4 // at full volume; keys are short and soft
)

// Typing returns a WAV file of every key in a script, each at its time, for
// playing alongside the title. One recording keeps the keys in step, which
// starting a sound for each one would not. Volume runs from 0 to 1. The
// result is nil when there is nothing to hear.
func Typing(s title.Script, volume float64) []byte {
	if volume <= 0 || len(s.Keys) == 0 {
		return nil
	}
	end := s.Keys[len(s.Keys)-1].At + 100*time.Millisecond
	mix := make([]float64, samples(end))
	for _, k := range s.Keys {
		if k.Char != ' ' {
			strike(mix[samples(k.At):], k)
		}
	}
	soften(mix)

	wav := make([]byte, 44, 44+2*len(mix))
	copy(wav[0:], "RIFF")
	copy(wav[8:], "WAVEfmt ")
	le := binary.LittleEndian
	le.PutUint32(wav[4:], uint32(36+2*len(mix)))
	le.PutUint32(wav[16:], 16)
	le.PutUint16(wav[20:], 1) // PCM
	le.PutUint16(wav[22:], 1) // mono
	le.PutUint32(wav[24:], rate)
	le.PutUint32(wav[28:], rate*2)
	le.PutUint16(wav[32:], 2)
	le.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	le.PutUint32(wav[40:], uint32(2*len(mix)))
	for _, v := range mix {
		v = max(-1, min(1, v*volume*loudness))
		wav = le.AppendUint16(wav, uint16(int16(v*math.MaxInt16)))
	}
	return wav
}

// strike adds one key: a dry click under a short terminal blip. The pitch
// varies a little by character.
func strike(mix []float64, k title.Key) {
	freq, length, blip, click := 1320.0, .038, .15, .34
	if k.Quiet {
		freq, length, blip, click = 1760, .022, .07, .16
	}
	freq *= 1 + float64(k.Char%5-2)*.018
	const attack, grit = .002, .03
	for i := range min(samples(50*time.Millisecond), len(mix)) {
		t := float64(i) / rate
		if t < length {
			v := blip * t / attack
			if t >= attack {
				v = blip * math.Pow(.0001/blip, (t-attack)/(length-attack))
			}
			mix[i] += math.Copysign(v, math.Sin(2*math.Pi*freq*t))
		}
		if t < grit {
			mix[i] += click * (rand.Float64()*2 - 1) * math.Pow(1-t/grit, 6)
		}
	}
}

// soften is a low-pass filter at 5.2 kHz. It takes the edge off the square
// wave.
func soften(mix []float64) {
	w := 2 * math.Pi * 5200 / rate
	alpha := math.Sin(w) / math.Sqrt2
	a0 := 1 + alpha
	b1 := (1 - math.Cos(w)) / a0
	a1, a2 := -2*math.Cos(w)/a0, (1-alpha)/a0
	var x1, x2, y1, y2 float64
	for i, x := range mix {
		y := b1*(x/2+x1+x2/2) - a1*y1 - a2*y2
		x1, x2, y1, y2 = x, x1, y, y1
		mix[i] = y
	}
}

func samples(d time.Duration) int { return int(d.Seconds() * rate) }
