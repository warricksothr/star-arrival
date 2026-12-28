// Command star-arrival shows a cinematic title over Star Citizen when the
// player arrives somewhere.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/warricksothr/sctel"

	"github.com/warricksothr/star-arrival/internal/app"
	"github.com/warricksothr/star-arrival/internal/render"
	"github.com/warricksothr/star-arrival/internal/settings"
	"github.com/warricksothr/star-arrival/internal/title"
	"github.com/warricksothr/star-arrival/internal/win"
)

// version is stamped by the build: a tag, or a commit for a local build.
var version = "dev"

const (
	name     = "StarArrival"
	helpText = "Click Game Telemetry Passphrase in the game's Comms options to copy it. Then click this icon and choose Connect."
)

var sample = title.Title{Name: "New Babbage", Levels: []string{"microTech", "Stanton System"}}

func main() {
	addr := flag.String("addr", sctel.DefaultAddress, "`address` of the game, or of sctel replay")
	flag.Parse()

	// Windows ties a window to the thread that made it.
	runtime.LockOSThread()
	if !win.Only(name) {
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	dir = filepath.Join(dir, name)
	logCrashes(dir)

	ui, err := win.NewUI(name)
	if err != nil {
		panic(err)
	}
	p := &program{ui: ui, addr: *addr, settingsFile: filepath.Join(dir, "settings.json"),
		pictures: picturesFolder(dir), secretFile: filepath.Join(dir, "passphrase.bin")}
	p.settings, err = settings.Load(p.settingsFile)
	if err != nil {
		ui.Notify("Using the default settings", err.Error())
	}
	p.guide = app.New(screen{ui}, time.Duration(p.settings.Cooldown)*time.Second)
	ui.Menu, ui.Replay, ui.Style = p.menu, p.guide.Replay, p.style
	ui.Picture = p.picture
	ui.Pictures = func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.settings.Pictures
	}
	ui.Hold(p.settings.Recording)

	// The variable is for trying things out with sctel replay.
	if pass := os.Getenv("SCTEL_PASSPHRASE"); pass != "" {
		p.connect(pass, false)
	} else if pass, err := win.LoadSecret(p.secretFile); err == nil {
		p.connect(pass, false)
	} else {
		p.setStatus("not connected")
		ui.Notify("Connect to Star Citizen", helpText)
	}
	ui.Run()
	p.disconnect()
}

// logCrashes gives a crash somewhere to go: this program has no console.
func logCrashes(dir string) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.Create(filepath.Join(dir, "crash.txt"))
	if err != nil {
		return
	}
	defer f.Close()
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
}

// screen fits the UI to app.Screen.
type screen struct{ *win.UI }

func (s screen) Replay(t title.Title) { s.ReplayTitle(t) }

type program struct {
	ui           *win.UI
	guide        *app.Guide
	addr         string
	settingsFile string
	secretFile   string
	pictures     string // folder

	mu          sync.Mutex
	settings    settings.Settings
	status      string
	lastPicture string
	cancel      context.CancelFunc // ends the connection; nil without one
	done        chan struct{}      // closed when it has ended
}

func (p *program) setStatus(s string) {
	p.mu.Lock()
	p.status = s
	p.mu.Unlock()
	p.ui.Status(s)
}

func (p *program) style() (render.Style, float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return render.Style{Size: float64(p.settings.Size) / 100, Height: float64(p.settings.Height) / 100}, float64(p.settings.Volume) / 100
}

// picturesFolder is on this computer only. The Pictures folder is often synced
// to the cloud, and the Developer Terms keep telemetry on the player's device.
func picturesFolder(fallback string) string {
	if local, err := os.UserCacheDir(); err == nil {
		return filepath.Join(local, name, "pictures")
	}
	return filepath.Join(fallback, "pictures")
}

// picture saves a picture of a title, and says in the menu and in a log beside
// the pictures how that went.
func (p *program) picture(t title.Title, img image.Image, err error) {
	p.mu.Lock()
	s := p.settings
	p.mu.Unlock()
	now := time.Now()
	place := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, t.Name)
	file := fmt.Sprintf("%s %s (size %d, height %d).png", now.Format("2006-01-02 150405"), place, s.Size, s.Height)
	if err == nil {
		err = savePNG(filepath.Join(p.pictures, file), img)
	}
	result := "saved " + file
	last := "saved at " + now.Format("15:04:05")
	if err != nil {
		result = "no picture of " + t.Name + ": " + err.Error()
		last = "none, because " + err.Error()
		p.ui.Notify("No picture was saved", err.Error())
	}
	p.mu.Lock()
	p.lastPicture = last
	p.mu.Unlock()
	p.log(now, result)
}

func (p *program) log(now time.Time, line string) {
	if os.MkdirAll(p.pictures, 0o700) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(p.pictures, "log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s %s\r\n", now.Format(time.DateTime), version, line)
}

func savePNG(name string, img image.Image) (err error) {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, img)
}

// connect follows the game with a passphrase, and saves the passphrase once
// the game has accepted it.
func (p *program) connect(pass string, save bool) {
	p.disconnect()
	client, err := sctel.New(sctel.Config{Passphrase: pass, Address: p.addr})
	if err != nil {
		p.setStatus("not connected")
		p.ui.Notify("That is not a passphrase", helpText)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	p.mu.Lock()
	p.cancel, p.done = cancel, done
	p.mu.Unlock()
	p.setStatus("waiting for the game")
	go func() {
		defer close(done)
		defer client.Close()
		err := client.Run(ctx, sctel.Handler{
			Connected: func() {
				p.guide.Connected()
				p.setStatus("connected")
				p.ui.Listen(true)
				if save {
					save = false
					if err := win.SaveSecret(p.secretFile, pass); err != nil {
						p.ui.Notify("The passphrase was not saved", err.Error())
					} else {
						p.ui.Notify("Connected", "Titles are on. Press Ctrl+Alt+F8 in the game to see where you are.")
					}
				}
			},
			Frame: func(f *sctel.Frame) error {
				p.guide.Frame(f, time.Now())
				return nil
			},
			Waiting: func(error) {
				p.lost("waiting for the game")
			},
		})
		p.lost("not connected")
		switch {
		case errors.Is(err, sctel.ErrPassphrase):
			os.Remove(p.secretFile)
			p.ui.Notify("The game refused the passphrase", helpText)
		case errors.Is(err, sctel.ErrUnsupported):
			p.ui.Notify("This game version is not supported", "StarArrival needs an update for it.")
		}
	}()
}

func (p *program) lost(status string) {
	p.guide.Disconnected()
	p.ui.Listen(false)
	p.setStatus(status)
}

// disconnect ends the connection and waits until it has.
func (p *program) disconnect() {
	p.mu.Lock()
	cancel, done := p.cancel, p.done
	p.cancel, p.done = nil, nil
	p.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (p *program) menu() []win.Item {
	p.mu.Lock()
	status, s, last := p.status, p.settings, p.lastPicture
	p.mu.Unlock()
	items := []win.Item{
		{Text: name + " " + version + ": " + status},
		{},
		{Text: "Connect with the passphrase I copied", Do: func() {
			pass, err := p.ui.Clipboard()
			if err != nil {
				p.ui.Notify("Nothing to connect with", helpText)
				return
			}
			p.connect(strings.TrimSpace(pass), true)
		}},
	}
	if _, err := os.Stat(p.secretFile); err == nil {
		items = append(items, win.Item{Text: "Forget the passphrase", Do: func() {
			p.disconnect()
			if err := os.Remove(p.secretFile); err != nil {
				p.ui.Notify("The passphrase was not deleted", err.Error())
			}
		}})
	}
	if last == "" {
		last = "none yet"
	}
	return append(items,
		win.Item{},
		win.Item{Text: "Play a sample title", Do: func() { p.ui.Sample(sample) }},
		win.Item{Text: "Title size", Sub: p.choices(s.Size, []choice{{"Small", 75}, {"Normal", 100}, {"Large", 130}, {"Huge", 165}},
			func(s *settings.Settings, v int) { s.Size = v })},
		win.Item{Text: "Title height", Sub: p.choices(s.Height, []choice{{"In the corner", 10}, {"Above the status icons", 28}, {"Above the chat", 54}},
			func(s *settings.Settings, v int) { s.Height = v })},
		win.Item{Text: "Typing sound", Sub: p.choices(s.Volume, []choice{{"Off", 0}, {"Quiet", 18}, {"Normal", 35}, {"Loud", 70}},
			func(s *settings.Settings, v int) { s.Volume = v })},
		win.Item{Text: "Ready for recording (OBS)", Checked: s.Recording, Do: func() {
			s := p.change(func(s *settings.Settings) { s.Recording = !s.Recording })
			p.ui.Hold(s.Recording)
		}},
		win.Item{},
		win.Item{Text: "Save a picture of each title", Checked: s.Pictures, Do: func() {
			// The sample shows at once whether pictures work here.
			if p.change(func(s *settings.Settings) { s.Pictures = !s.Pictures }).Pictures {
				p.ui.Sample(sample)
			}
		}},
		win.Item{Text: "Last picture: " + last},
		win.Item{Text: "Open the pictures folder", Do: func() {
			err := os.MkdirAll(p.pictures, 0o700)
			if err == nil {
				err = win.Open(p.pictures)
			}
			if err != nil {
				p.ui.Notify("The folder did not open", err.Error())
			}
		}},
		win.Item{},
		win.Item{Text: "Quit", Do: p.ui.Quit},
	)
}

// change edits the settings, saves them and returns them.
func (p *program) change(edit func(*settings.Settings)) settings.Settings {
	p.mu.Lock()
	edit(&p.settings)
	s := p.settings
	p.mu.Unlock()
	if err := s.Save(p.settingsFile); err != nil {
		p.ui.Notify("The setting was not saved", err.Error())
	}
	return s
}

type choice struct {
	text  string
	value int
}

// choices is a submenu that sets one value, and plays the sample to show it.
func (p *program) choices(now int, all []choice, set func(*settings.Settings, int)) []win.Item {
	var items []win.Item
	for _, c := range all {
		items = append(items, win.Item{Text: c.text, Checked: c.value == now, Do: func() {
			p.change(func(s *settings.Settings) { set(s, c.value) })
			p.ui.Sample(sample)
		}})
	}
	return items
}
