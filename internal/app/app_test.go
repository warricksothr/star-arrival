package app

import (
	"slices"
	"testing"
	"time"

	"github.com/warricksothr/sctel"
	"github.com/warricksothr/sctel/telemetryv1"

	"github.com/warricksothr/star-arrival/internal/title"
)

type screen []string

func (s *screen) Arrive(t title.Title) { *s = append(*s, "arrive "+t.Name+" / "+t.Context()) }
func (s *screen) Replay(t title.Title) { *s = append(*s, "replay "+t.Name) }
func (s *screen) Hide()                { *s = append(*s, "hide") }
func (s *screen) Interrupt(string) {
	if n := len(*s); n == 0 || (*s)[n-1] != "interrupt" {
		*s = append(*s, "interrupt")
	}
}

func at(change func(*sctel.Frame), names ...string) *sctel.Frame {
	loc := &telemetryv1.ActorLocation{}
	for _, n := range names {
		loc.Hierarchy = append(loc.Hierarchy, &telemetryv1.LocationName{Id: n, DisplayName: n})
	}
	f := &sctel.Frame{
		Game:    &telemetryv1.GameFrame{State: telemetryv1.GameState_GAME_STATE_IN_GAME},
		Actor:   &telemetryv1.ActorFrame{State: &telemetryv1.ActorState{Location: loc}},
		Vehicle: &telemetryv1.VehicleFrame{State: &telemetryv1.VehicleState{QuantumTravel: &telemetryv1.VehicleQuantumTravel{}}},
	}
	if change != nil {
		change(f)
	}
	return f
}

func TestGuide(t *testing.T) {
	var s screen
	g := New(&s, time.Minute)
	now := time.Now()
	fly := func(f *sctel.Frame) {
		for range 12 {
			now = now.Add(50 * time.Millisecond)
			g.Frame(f, now)
		}
	}
	quantum := func(f *sctel.Frame) {
		f.Vehicle.State.QuantumTravel.State = telemetryv1.QuantumTravelState_QUANTUM_TRAVEL_STATE_TRAVELING
	}
	g.Replay() // nowhere yet
	g.Connected()
	fly(at(nil, "Stanton System"))
	fly(at(nil, "Stanton System", "Hurston"))
	fly(at(quantum, "Stanton System", "Crusader"))
	g.Replay()
	fly(at(nil, "Stanton System", "Crusader"))
	fly(at(func(f *sctel.Frame) { f.Game.MenuOpen = true }, "Stanton System", "Crusader"))
	fly(at(nil))
	g.Replay() // the location is unknown now, so the last one counts
	g.Disconnected()
	g.Disconnected() // each failed attempt to reconnect says so again
	g.Replay()
	want := []string{"arrive Hurston / Stanton System", "interrupt", "replay Crusader", "arrive Crusader / Stanton System", "interrupt", "replay Crusader", "hide"}
	if !slices.Equal([]string(s), want) {
		t.Errorf("got  %q\nwant %q", []string(s), want)
	}
}
