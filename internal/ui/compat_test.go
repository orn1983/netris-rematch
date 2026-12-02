package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"netris-rematch/internal/game"
)

func TestCompatibilityLayoutAndGuideFairness(t *testing.T) {
	for _, size := range [][2]int{{74, 24}, {112, 48}} {
		a, s := themeApp(t, size[0], size[1], Options{Demo: true})
		original := a.state.Match.Players[0]
		l := game.NewLegacy(42, false, .3)
		l.Match.Players[0].Board = original.Board
		l.Match.Players[0].Piece = original.Piece
		l.Match.Players[0].Lines = 18
		l.Match.Players[1] = original
		l.Match.Players[1].Next = -1
		a.solo = nil
		a.state.Match = l.Match
		a.state.Names[1] = "Original Netris"
		a.guide = guideGhost
		a.draw()
		out := textScreen(s)
		if strings.Contains(out, "UP NEXT") || strings.Contains(out, "NEXT PIECE") {
			t.Fatal("legacy layout leaked preview")
		}
		if !strings.Contains(out, "NETRIS COMPAT") {
			t.Fatal("legacy label missing")
		}
		if a.effectiveGuide() != guideFloor || a.guide != guideGhost {
			t.Fatal("compatibility must suppress ghost without changing normal preference")
		}
		a.cycleGuide()
		if a.effectiveGuide() != guideOff {
			t.Fatal("legacy toggle did not select off")
		}
		a.cycleGuide()
		if a.effectiveGuide() != guideFloor {
			t.Fatal("legacy toggle leaked ghost")
		}
		if size[0] == 112 {
			a.draw()
			s.Show()
			capture(t, s, "netris-rematch-compat")
		}
	}
}
func TestCompatibilityLobbyToggle(t *testing.T) {
	a, s := themeApp(t, 80, 24, Options{})
	a.handle(keyEvent(tcell.KeyRune, 'v'))
	if !a.opt.Compat {
		t.Fatal("V did not choose Netris")
	}
	a.draw()
	if !strings.Contains(textScreen(s), "Network: NETRIS") {
		t.Fatal("protocol label missing")
	}
	a.handle(keyEvent(tcell.KeyRune, '1'))
	if a.state.Match.Legacy {
		t.Fatal("compatibility network selection changed solo mode")
	}
	a.handle(keyEvent(tcell.KeyEscape, 0))
	a.state.Match.Legacy = true
	a.guide = guideGhost
	if a.effectiveGuide() != guideGhost {
		t.Fatal("leaving compatibility restricted lobby guide preference")
	}
}
func TestRenamedConfigurationPath(t *testing.T) {
	t.Setenv("NETRIS_REMATCH_CONFIG", "")
	t.Setenv("NOTRIS_CONFIG", "")
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(filepath.Dir(path)) != "netris-rematch" {
		t.Fatal(path)
	}
	custom := filepath.Join(t.TempDir(), "settings.json")
	t.Setenv("NETRIS_REMATCH_CONFIG", custom)
	got, err := ConfigPath()
	if err != nil || got != custom {
		t.Fatal("new config override not respected")
	}
	// An explicitly isolated path must never import the real user's settings.
	if _, err := readPreferenceData(custom); !os.IsNotExist(err) {
		t.Fatal("custom path did not stay isolated")
	}
}
