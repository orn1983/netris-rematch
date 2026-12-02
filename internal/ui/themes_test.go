package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func themeApp(t *testing.T, w, h int, opt Options) (*App, tcell.SimulationScreen) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(w, h)
	opt.Port = "9284"
	opt.Name = "Player"
	opt.Seed = 42
	opt.Interval = .3
	a, err := New(s, opt)
	if err != nil {
		s.Fini()
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close(); s.Fini() })
	return a, s
}
func keyEvent(code tcell.Key, r rune) *tcell.EventKey { return tcell.NewEventKey(code, r, 0) }
func TestThemePersistenceAndCancel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notris", "settings.json")
	a, s := themeApp(t, 80, 24, Options{ConfigPath: path})
	if themes[a.themeIndex].id != "b5" {
		t.Fatal("B5 must be the default")
	}
	a.handle(keyEvent(tcell.KeyRune, 't'))
	a.draw()
	if !a.themeOpen || !strings.Contains(textScreen(s), "THEME / LIVE PREVIEW") {
		t.Fatal("selector did not open")
	}
	a.handle(keyEvent(tcell.KeyDown, 0))
	if themes[a.themeIndex].id != "b2" {
		t.Fatal("down did not preview B2")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("preview wrote settings")
	}
	a.handle(keyEvent(tcell.KeyEscape, 0))
	if a.themeOpen || themes[a.themeIndex].id != "b5" {
		t.Fatal("cancel did not restore theme")
	}
	a.handle(keyEvent(tcell.KeyF2, 0))
	a.handle(keyEvent(tcell.KeyRune, '6'))
	a.handle(keyEvent(tcell.KeyEnter, 0))
	if a.themeOpen {
		t.Fatal("save did not close selector")
	}
	saved, err := readTheme(path)
	if err != nil || saved != "f" {
		t.Fatalf("saved %q: %v", saved, err)
	}
	next, _ := themeApp(t, 80, 24, Options{ConfigPath: path})
	if themes[next.themeIndex].id != "f" {
		t.Fatal("next launch lost theme")
	}
	override, _ := themeApp(t, 80, 24, Options{ConfigPath: path, Theme: "B3"})
	if themes[override.themeIndex].id != "b3" {
		t.Fatal("explicit theme did not override saved theme")
	}
	saved, _ = readTheme(path)
	if saved != "f" {
		t.Fatal("command-line override changed preferences without confirmation")
	}
}
func TestThemeModalConsumesMovesAndRespectsBindings(t *testing.T) {
	a, _ := themeApp(t, 80, 24, Options{Demo: true})
	before := a.state.Match
	a.handle(keyEvent(tcell.KeyRune, 't'))
	a.handle(keyEvent(tcell.KeyLeft, 0))
	a.handle(keyEvent(tcell.KeyRune, ' '))
	a.handle(keyEvent(tcell.KeyRune, 'j'))
	if !reflect.DeepEqual(before, a.state.Match) {
		t.Fatal("theme browsing changed match")
	}
	a.handle(keyEvent(tcell.KeyEscape, 0))
	a.bindings[key{tcell.KeyRune, 't'}] = a.bindings[key{tcell.KeyRune, 'j'}]
	x := a.state.Match.Players[0].Piece.X
	a.handle(keyEvent(tcell.KeyRune, 't'))
	if a.themeOpen || a.state.Match.Players[0].Piece.X != x-1 {
		t.Fatal("theme shortcut took over a remapped key")
	}
	a.handle(keyEvent(tcell.KeyF2, 0))
	if !a.themeOpen {
		t.Fatal("F2 must always open themes")
	}
	a.handle(keyEvent(tcell.KeyRune, 'p'))
	if !a.state.Match.Paused() {
		t.Fatal("pause unavailable while selecting theme")
	}
}
func TestAddressFieldKeepsThemeShortcutAsText(t *testing.T) {
	a, _ := themeApp(t, 80, 24, Options{})
	a.handle(keyEvent(tcell.KeyRune, '3'))
	a.handle(keyEvent(tcell.KeyCtrlU, 0))
	for _, r := range "test-host" {
		a.handle(keyEvent(tcell.KeyRune, r))
	}
	if a.themeOpen || a.address != "test-host" {
		t.Fatal("T interrupted address input")
	}
}
func TestAllThemeLayouts(t *testing.T) {
	for _, theme := range themes {
		for _, size := range [][2]int{{74, 24}, {112, 48}} {
			a, s := themeApp(t, size[0], size[1], Options{Theme: theme.id, Demo: true})
			a.draw()
			if out := textScreen(s); !strings.Contains(out, "UP NEXT") || !strings.Contains(out, "T theme") {
				t.Fatalf("broken layout for %s at %v", theme.id, size)
			}
			if size[0] == 112 {
				capture(t, s, "notris-theme-"+theme.id)
			}
			a.handle(keyEvent(tcell.KeyF2, 0))
			a.draw()
			if out := textScreen(s); !strings.Contains(out, "THEME / LIVE PREVIEW") || !strings.Contains(out, "Beveled glass") || !strings.Contains(out, "Amber phosphor") {
				t.Fatalf("selector clipped for %s at %v", theme.id, size)
			}
			if theme.id == "b5" && size[0] == 112 {
				capture(t, s, "notris-theme-selector")
			}
		}
	}
}
func TestThemePaletteIsPerApp(t *testing.T) {
	a, _ := themeApp(t, 80, 24, Options{Theme: "b5"})
	original := a.palette
	b, _ := themeApp(t, 80, 24, Options{Theme: "f"})
	if a.palette != original || a.palette == b.palette {
		t.Fatal("theme palette leaked between apps")
	}
}
func TestInvalidThemePreferencesAndWriteFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"theme":"missing"}`), 0600); err != nil {
		t.Fatal(err)
	}
	a, _ := themeApp(t, 80, 24, Options{ConfigPath: path})
	if themes[a.themeIndex].id != "b5" || a.themeNotice == "" {
		t.Fatal("invalid saved theme should fall back to B5")
	}
	s := tcell.NewSimulationScreen("UTF-8")
	s.Init()
	defer s.Fini()
	if app, err := New(s, Options{Theme: "missing"}); err == nil {
		app.Close()
		t.Fatal("unknown explicit theme accepted")
	}
	// A file in place of the preference directory makes an actual write fail.
	blocked := filepath.Join(t.TempDir(), "blocked")
	os.WriteFile(blocked, []byte("file"), 0600)
	a.opt.ConfigPath = filepath.Join(blocked, "settings.json")
	a.openThemes()
	a.applyTheme(1)
	a.commitTheme()
	if !a.themeOpen || !strings.Contains(a.themeNotice, "Could not save") {
		t.Fatal("save failure was hidden")
	}
	a.cancelThemes()
	if themes[a.themeIndex].id != "b5" {
		t.Fatal("failed save could not be cancelled")
	}
}
func TestSavedThemeIsCompleteJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, theme := range themes {
		if err := saveTheme(path, theme.id); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil || !json.Valid(data) {
			t.Fatal("invalid preference file")
		}
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".settings-*"))
	if len(files) != 0 {
		t.Fatal("temporary preferences left behind")
	}
}
func TestThemeMouseSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a, _ := themeApp(t, 80, 24, Options{ConfigPath: path})
	a.openThemes()
	a.draw()
	var choice hit
	for _, h := range a.hits {
		if h.id == "theme-choice:2" {
			choice = h
		}
	}
	if choice.id == "" {
		t.Fatal("missing theme hit target")
	}
	a.handle(tcell.NewEventMouse(choice.x+1, choice.y, tcell.Button1, 0))
	saved, err := readTheme(path)
	if err != nil || saved != "b3" || a.themeOpen {
		t.Fatal("mouse selection did not save B3")
	}
}
