package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	name := filepath.Join(t.TempDir(), "new", "settings.json")
	if s, err := Load(name); err != nil || s != Default {
		t.Fatalf("no file: %+v, %v", s, err)
	}
	want := Settings{Size: 125, Height: 10, Volume: 0, Cooldown: 0, Recording: true}
	if err := want.Save(name); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(name); err != nil || s != want {
		t.Fatalf("got %+v, %v", s, err)
	}
	for body, want := range map[string]Settings{
		`{"size":9000,"volume":-5}`: {Size: 200, Height: 28, Volume: 0, Cooldown: 60},
		`{"volume":10}`:             {Size: 100, Height: 28, Volume: 10, Cooldown: 60},
		`{"size":"big"}`:            Default,
		`nonsense`:                  Default,
	} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, _ := Load(name); s != want {
			t.Errorf("%s gave %+v", body, s)
		}
	}
}
