// Package app decides when a title shows.
package app

import (
	"sync"
	"time"

	"github.com/warricksothr/sctel"
	"github.com/warricksothr/sctel/arrival"
	"github.com/warricksothr/sctel/telemetryv1"

	"github.com/warricksothr/star-arrival/internal/title"
)

// Screen shows titles. Its methods return without waiting.
type Screen interface {
	// Arrive shows a title because the player arrived.
	Arrive(title.Title)
	// Replay shows a title because the player asked for it.
	Replay(title.Title)
	// Interrupt hides a title from Arrive and leaves one from Replay alone.
	Interrupt(why string)
	// Hide hides a title about the game.
	Hide()
}

// Guide turns telemetry into titles. It is safe for concurrent use.
type Guide struct {
	screen Screen

	mu       sync.Mutex
	arrivals *arrival.Detector
	where    arrival.Path // last known; menus and loading screens omit it
	live     bool         // connected
}

// New returns a Guide that stays quiet about a place for the given time after
// showing it.
func New(screen Screen, cooldown time.Duration) *Guide {
	d := arrival.New()
	d.Cooldown = cooldown
	return &Guide{screen: screen, arrivals: d}
}

// Connected starts over: the player may be anywhere.
func (g *Guide) Connected() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reset(true)
}

func (g *Guide) reset(live bool) {
	g.arrivals.Reset()
	g.where, g.live = nil, live
}

// Disconnected hides the title of a game that is gone. It may be called again
// while there is still no game.
func (g *Guide) Disconnected() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.live {
		g.screen.Hide()
	}
	g.reset(false)
}

// Frame takes the next telemetry frame.
func (g *Guide) Frame(f *sctel.Frame, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	path, arrived := g.arrivals.Next(f, now)
	if p := g.arrivals.Where(f); len(p) > 0 {
		g.where = p
	}
	if arrived {
		g.screen.Arrive(title.Of(path))
	} else if why := g.away(f); why != "" {
		g.screen.Interrupt(why)
	}
}

// Replay shows where the player is, if that is known.
func (g *Guide) Replay() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.where) > 0 {
		g.screen.Replay(title.Of(g.where))
	}
}

// away says how the player has left the scene a title belongs to, or "".
func (g *Guide) away(f *sctel.Frame) string {
	switch {
	case f.GetGame().GetState() != telemetryv1.GameState_GAME_STATE_IN_GAME:
		return "the game was loading"
	case f.GetGame().GetMenuOpen():
		return "the game's menu was open"
	case f.GetVehicle().GetState().GetQuantumTravel().GetState() == telemetryv1.QuantumTravelState_QUANTUM_TRAVEL_STATE_TRAVELING:
		return "quantum travel began"
	case len(f.GetActor().GetState().GetLocation().GetHierarchy()) == 0:
		return "the game stopped reporting a location"
	case g.arrivals.Jumping():
		return "a jump began"
	}
	return ""
}
