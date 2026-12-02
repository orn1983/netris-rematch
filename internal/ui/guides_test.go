package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"netris-rematch/internal/game"
)

func TestGuideCycleAndSavedThemeMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	// Preferences written by the previous release contain only a theme.
	os.WriteFile(path, []byte(`{"theme":"b3"}`), 0600)
	a, _ := themeApp(t, 80, 24, Options{ConfigPath: path, Demo: true})
	if a.guide != guideFloor || themes[a.themeIndex].id != "b3" {
		t.Fatal("existing preferences did not default to floor guide")
	}
	before := a.state.Match
	for _, want := range []guideMode{guideGhost, guideOff, guideFloor} {
		a.handle(keyEvent(tcell.KeyRune, 'g'))
		if a.guide != want {
			t.Fatalf("G selected %s, want %s", a.guide.id(), want.id())
		}
		if saved, err := readGuide(path); err != nil || saved != want {
			t.Fatalf("guide not saved: %v", err)
		}
		if saved, _ := readTheme(path); saved != "b3" {
			t.Fatal("guide change lost theme")
		}
	}
	if !reflect.DeepEqual(before, a.state.Match) {
		t.Fatal("guide cycle changed match state")
	}
	a.cycleGuide()
	next, _ := themeApp(t, 80, 24, Options{ConfigPath: path})
	if next.guide != guideGhost {
		t.Fatal("guide did not persist across launch")
	}
	next.openThemes()
	next.applyTheme(3)
	next.commitTheme()
	if saved, _ := readGuide(path); saved != guideGhost {
		t.Fatal("theme change lost guide")
	}
	// A session-only theme override must not become permanent via G.
	override, _ := themeApp(t, 80, 24, Options{ConfigPath: path, Theme: "b5"})
	override.cycleGuide()
	if saved, _ := readTheme(path); saved != "a" {
		t.Fatal("guide toggle saved session-only theme override")
	}
}
func TestFloorColumnSemantics(t *testing.T) {
	p := game.Player{Piece: game.Piece{Kind: 4, X: 5, Y: 12}}
	columns := floorColumns(p, 20)
	for x, on := range columns {
		if on != (x >= 4 && x <= 6) {
			t.Fatal("T footprint should mark its three columns")
		}
	}
	// Changing stack heights does not change the floor guide.
	for y := 0; y < 10; y++ {
		p.Board[y][5] = 1
	}
	if floorColumns(p, 20) != columns {
		t.Fatal("floor indicator used landing height")
	}
	p.Piece = game.Piece{Kind: 0, Rotation: 1, X: 7, Y: 20}
	columns = floorColumns(p, 20)
	for x, on := range columns {
		if on != (x == 7) {
			t.Fatal("visible part of vertical I should mark one column")
		}
	}
	p.Piece.Y = 25
	for _, on := range floorColumns(p, 20) {
		if on {
			t.Fatal("fully hidden piece marked the floor")
		}
	}
	p.Piece.Y = 10
	p.Lost = true
	for _, on := range floorColumns(p, 20) {
		if on {
			t.Fatal("lost piece marked the floor")
		}
	}
}
func TestBlankBoardHasNoDots(t *testing.T) {
	for _, theme := range themes {
		for _, size := range [][2]int{{74, 24}, {112, 48}} {
			a, s := themeApp(t, size[0], size[1], Options{Theme: theme.id, Demo: true})
			p := &a.state.Match.Players[0]
			*p = game.Player{Lost: true}
			a.guide = guideOff
			a.draw()
			s.Show()
			l := a.layout()
			for y := l.top + 1; y < l.top+1+20*l.ch; y++ {
				for x := l.main + 1; x < l.main+1+10*l.cw; x++ {
					r, _, _, _ := s.GetContent(x, y)
					if r != ' ' {
						t.Fatalf("%s at %v: nonblank empty cell %q", theme.id, size, r)
					}
				}
			}
		}
	}
}
func TestGuidesRenderInCompactExpandedAndASCII(t *testing.T) {
	for _, size := range [][2]int{{74, 24}, {112, 48}} {
		for _, ascii := range []bool{false, true} {
			a, s := themeApp(t, size[0], size[1], Options{Demo: true, ASCII: ascii})
			l := a.layout()
			p := a.state.Match.Players[0]
			for _, mode := range []guideMode{guideFloor, guideGhost, guideOff} {
				a.guide = mode
				a.draw()
				s.Show()
				columns := floorColumns(p, 20)
				for col, on := range columns {
					// The center of each segment is guaranteed to contain its heavy rule.
					r, _, _, _ := s.GetContent(l.main+1+col*l.cw+l.cw/2, l.top+20*l.ch+1)
					expected := '─'
					if ascii {
						expected = '-'
					}
					if mode == guideFloor && on {
						expected = '━'
						if l.cw == 2 {
							expected = '╸'
						}
						if ascii {
							expected = '='
						}
					}
					if r != expected {
						t.Fatalf("%s at %v ASCII=%v column %d: got %q, want %q", mode.id(), size, ascii, col, r, expected)
					}
				}
				// The projected landing cells appear only in ghost mode.
				c := p.Ghost().Cells()[0]
				r, _, _, _ := s.GetContent(l.main+1+c.X*l.cw, l.top+1+(19-c.Y)*l.ch)
				if mode == guideGhost {
					want := '░'
					if ascii {
						want = ':'
					}
					if r != want {
						t.Fatal("ghost silhouette missing")
					}
				} else if r != ' ' {
					t.Fatalf("%s leaked a landing silhouette %q", mode.id(), r)
				}
				if size[0] == 112 && !ascii {
					capture(t, s, "notris-guide-"+mode.id())
				}
			}
		}
	}
}
func TestGuideFollowsMovementAndRotation(t *testing.T) {
	a, s := themeApp(t, 112, 48, Options{Demo: true})
	a.guide = guideFloor
	a.draw()
	s.Show()
	original := floorColumns(a.state.Match.Players[0], 20)
	a.handle(keyEvent(tcell.KeyLeft, 0))
	a.handle(keyEvent(tcell.KeyUp, 0))
	a.draw()
	s.Show()
	p := a.state.Match.Players[0]
	changed := floorColumns(p, 20)
	if changed == original {
		t.Fatal("movement/rotation did not change guide footprint")
	}
	l := a.layout()
	for col, on := range changed {
		r, _, _, _ := s.GetContent(l.main+1+col*l.cw+1, l.top+20*l.ch+1)
		if (r == '━') != on {
			t.Fatal("floor retained stale indicator")
		}
	}
}
func TestGuideControlsInLobbyAddressAndThemeSelector(t *testing.T) {
	a, _ := themeApp(t, 80, 24, Options{})
	a.handle(keyEvent(tcell.KeyRune, 'g'))
	if a.guide != guideGhost {
		t.Fatal("lobby G unavailable")
	}
	a.handle(keyEvent(tcell.KeyRune, '3'))
	a.handle(keyEvent(tcell.KeyCtrlU, 0))
	for _, r := range "gaming-host" {
		a.handle(keyEvent(tcell.KeyRune, r))
	}
	if a.address != "gaming-host" || a.guide != guideGhost {
		t.Fatal("address G was intercepted")
	}
	a.handle(keyEvent(tcell.KeyEscape, 0))
	a.openThemes()
	a.handle(keyEvent(tcell.KeyRune, 'G'))
	if a.guide != guideOff || !a.themeOpen {
		t.Fatal("guide toggle unavailable in selector")
	}
	a.handle(keyEvent(tcell.KeyEscape, 0))
	if a.guide != guideOff {
		t.Fatal("cancelling theme undid guide preference")
	}
}
func TestBadGuideFallsBackToFloor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"theme":"b2","guide":"unknown"}`), 0600)
	a, _ := themeApp(t, 80, 24, Options{ConfigPath: path})
	if a.guide != guideFloor || themes[a.themeIndex].id != "b2" {
		t.Fatal("invalid guide should keep theme and default to floor")
	}
	blocked := filepath.Join(t.TempDir(), "blocked")
	os.WriteFile(blocked, []byte("file"), 0600)
	a.opt.ConfigPath = filepath.Join(blocked, "settings.json")
	a.cycleGuide()
	if a.guide != guideGhost || !strings.Contains(a.guideNotice, "could not save") {
		t.Fatal("failed preference write lost guide or its error")
	}
}
