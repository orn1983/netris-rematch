package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"netris-rematch/internal/game"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T, w, h int, demo bool) (*App, tcell.SimulationScreen) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(w, h)
	a, err := New(s, Options{Port: "9284", Name: "Player", Seed: 42, Interval: .3, Demo: demo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close(); s.Fini() })
	return a, s
}
func textScreen(s tcell.SimulationScreen) string {
	s.Show()
	cells, w, h := s.GetContents()
	var out strings.Builder
	for y := range h {
		for x := range w {
			c := cells[y*w+x]
			if len(c.Runes) > 0 {
				out.WriteRune(c.Runes[0])
			} else {
				out.WriteByte(' ')
			}
		}
		out.WriteByte('\n')
	}
	return out.String()
}
func TestResponsiveRendering(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {74, 24}, {100, 32}, {120, 50}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, s := testApp(t, size[0], size[1], true)
			a.draw()
			out := textScreen(s)
			for _, want := range []string{"UP NEXT", "YOU", "LINES", "SPACE drop"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s at %v\n%s", want, size, out)
				}
			}
			if size[0] == 80 {
				capture(t, s, "notris-tui-compact")
			}
			if size[0] == 120 {
				capture(t, s, "notris-tui-large")
			}
		})
	}
}
func TestLobbyAndKeys(t *testing.T) {
	a, s := testApp(t, 80, 24, false)
	a.draw()
	if !strings.Contains(textScreen(s), "Join a friend") {
		t.Fatal("missing lobby")
	}
	capture(t, s, "notris-tui-lobby")
	a.handle(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if a.solo == nil {
		t.Fatal("enter did not start solo")
	}
	next := a.solo.Players[0].Next
	a.handle(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	a.update(.31)
	if a.solo.Players[0].Piece.Kind != next {
		t.Fatal("next preview wrong after drop")
	}
	a.handle(tcell.NewEventKey(tcell.KeyRune, 'p', 0))
	if !a.solo.Paused() {
		t.Fatal("P did not pause")
	}
	a.handle(tcell.NewEventKey(tcell.KeyRune, 's', 0))
	if a.spy {
		t.Fatal("spy toggle failed")
	}
	a.handle(tcell.NewEventKey(tcell.KeyEscape, 0, 0))
	if a.scene != "menu" {
		t.Fatal("escape did not return")
	}
	a.handle(tcell.NewEventKey(tcell.KeyRune, '3', 0))
	a.handle(tcell.NewEventKey(tcell.KeyCtrlU, 0, 0))
	for _, r := range "example.com:1234" {
		a.handle(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	if a.address != "example.com:1234" {
		t.Fatal("address editing")
	}
}
func TestSmallTerminalPausesSolo(t *testing.T) {
	a, s := testApp(t, 80, 24, false)
	a.startSolo()
	s.SetSize(60, 20)
	a.update(.1)
	if !a.solo.Paused() {
		t.Fatal("small terminal did not pause")
	}
	a.draw()
	if !strings.Contains(textScreen(s), "Resize") {
		t.Fatal("missing resize prompt")
	}
	s.SetSize(80, 24)
	a.update(.1)
	if a.solo.Paused() {
		t.Fatal("restore did not resume")
	}
	a.input(game.Pause)
	s.SetSize(50, 20)
	a.update(.1)
	s.SetSize(80, 24)
	a.update(.1)
	if !a.solo.Paused() {
		t.Fatal("manual pause was lost")
	}
}
func TestLegacyRemapping(t *testing.T) {
	b, err := bindings("asd xmzf^l")
	if err != nil {
		t.Fatal(err)
	}
	if b[key{tcell.KeyRune, 'a'}] != game.Left || b[key{tcell.KeyCtrlL, 0}] != "redraw" {
		t.Fatal("wrong mapping")
	}
	for _, bad := range []string{"jj", "^", "abcdefghijk"} {
		if _, err := bindings(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
func TestEventLoop(t *testing.T) {
	a, s := testApp(t, 80, 24, false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	s.InjectKey(tcell.KeyEnter, 0, 0)
	s.InjectKey(tcell.KeyRune, 'p', 0)
	s.InjectKey(tcell.KeyRune, 'q', 0)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("event loop did not quit")
	}
	if a.solo == nil || !a.solo.Paused() {
		t.Fatal("terminal events did not reach game")
	}
}
func TestASCIIMonochrome(t *testing.T) {
	a, s := testApp(t, 80, 24, true)
	a.opt.ASCII = true
	a.opt.Mono = true
	a.draw()
	out := textScreen(s)
	if !strings.Contains(out, "[]") {
		t.Fatal("missing ASCII blocks")
	}
}

// Optional developer captures are actual tcell cells, rather than mock screens.
func capture(t *testing.T, s tcell.SimulationScreen, name string) {
	t.Helper()
	dir := os.Getenv("NOTRIS_CAPTURE_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	cells, w, h := s.GetContents()
	type cell struct {
		Text   string
		FG, BG int32
		Bold   bool
	}
	out := struct {
		Width, Height int
		Cells         []cell
	}{Width: w, Height: h}
	for _, c := range cells {
		fg, bg, attr := c.Style.Decompose()
		out.Cells = append(out.Cells, cell{string(c.Runes), fg.Hex(), bg.Hex(), attr&tcell.AttrBold != 0})
	}
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}

type countingScreen struct {
	tcell.Screen
	writes int
}

func (s *countingScreen) SetContent(x, y int, r rune, comb []rune, style tcell.Style) {
	s.writes++
	s.Screen.SetContent(x, y, r, comb, style)
}
func TestStaticFrameDoesNotRedraw(t *testing.T) {
	a, s := testApp(t, 80, 24, true)
	counted := &countingScreen{Screen: s}
	a.screen = counted
	a.draw()
	s.Show()
	counted.writes = 0
	a.draw()
	s.Show()
	if counted.writes != 0 {
		t.Fatalf("unchanged frame wrote %d cells", counted.writes)
	}
	a.handle(tcell.NewEventKey(tcell.KeyLeft, 0, 0))
	a.draw()
	if counted.writes == 0 || counted.writes > 80 {
		t.Fatalf("piece move wrote %d cells", counted.writes)
	}
}
