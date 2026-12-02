package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

type theme struct{ id, name, description string }

var themes = [...]theme{
	{"b5", "Beveled glass", "Light top edge, shaded underside"},
	{"b2", "Soft fill", "Brighter interior, pale colored edges"},
	{"b3", "Bold edge", "Heavy rounded rules, strong silhouette"},
	{"a", "Solid blocks", "Clean, flat blocks in seven colors"},
	{"d", "Dot matrix", "Braille dots with a pixel texture"},
	{"f", "Amber phosphor", "Warm amber, shaded character blocks"},
}

type palette struct {
	bg, surface, grid, dim, bright, mint tcell.Color
	colors                               [8]tcell.Color
}

func paletteFor(id string) palette {
	p := palette{
		bg: tcell.NewHexColor(0x0b1120), surface: tcell.NewHexColor(0x121d2e), grid: tcell.NewHexColor(0x223149),
		dim: tcell.NewHexColor(0x8796ae), bright: tcell.NewHexColor(0xe9f1f5), mint: tcell.NewHexColor(0x87edc7),
		colors: [8]tcell.Color{tcell.NewHexColor(0x67cef1), tcell.NewHexColor(0xc3a0ef), tcell.NewHexColor(0x73dfbd), tcell.NewHexColor(0xffcd83), tcell.NewHexColor(0xb3bfff), tcell.NewHexColor(0x9cdd8c), tcell.NewHexColor(0xf18fa4), tcell.NewHexColor(0x8b9caf)},
	}
	if id == "f" {
		p.bg = tcell.NewHexColor(0x100e09)
		p.surface = tcell.NewHexColor(0x1a170f)
		p.grid = tcell.NewHexColor(0x493b26)
		p.dim = tcell.NewHexColor(0xab9473)
		p.bright = tcell.NewHexColor(0xffe8bf)
		p.mint = tcell.NewHexColor(0xffbe62)
		for i := range p.colors {
			p.colors[i] = tcell.NewHexColor(0xf1b45d)
		}
	}
	return p
}
func themeIndex(id string) (int, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	for i, t := range themes {
		if t.id == id {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unknown theme %q; choose b5, b2, b3, a, d, or f", id)
}

// ConfigPath returns the platform's per-user preference location. The override
// makes isolated sessions and scripted terminal tests possible without touching
// a real user's settings.
func ConfigPath() (string, error) {
	if path := os.Getenv("NETRIS_REMATCH_CONFIG"); path != "" {
		return path, nil
	}
	if path := os.Getenv("NOTRIS_CONFIG"); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "netris-rematch", "settings.json"), nil
}

type preferences struct {
	Theme string `json:"theme"`
	Guide string `json:"guide,omitempty"`
}

func readTheme(path string) (string, error) {
	data, err := readPreferenceData(path)
	if err != nil {
		return "", err
	}
	var p preferences
	if err := json.Unmarshal(data, &p); err != nil {
		return "", err
	}
	if _, err := themeIndex(p.Theme); err != nil {
		return "", err
	}
	return p.Theme, nil
}
func saveTheme(path, id string) error {
	return updatePreferences(path, func(p *preferences) { p.Theme = id })
}

// Merge each preference into the file so changing one setting preserves the
// other, including when the active theme is a command-line-only override.
func updatePreferences(path string, update func(*preferences)) error {
	if path == "" {
		return nil
	}
	p := preferences{Theme: "b5", Guide: "floor"}
	if data, err := readPreferenceData(path); err == nil {
		var saved preferences
		if json.Unmarshal(data, &saved) == nil {
			p = saved
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if p.Theme == "" {
		p.Theme = "b5"
	}
	if p.Guide == "" {
		p.Guide = "floor"
	}
	update(&p)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
func (a *App) initTheme() error {
	id := a.opt.Theme
	if id == "" && a.opt.ConfigPath != "" {
		saved, err := readTheme(a.opt.ConfigPath)
		if err == nil {
			id = saved
		} else if !errors.Is(err, os.ErrNotExist) {
			a.themeNotice = "Saved theme could not be read; using B5."
		}
	}
	if id == "" {
		id = "b5"
	}
	index, err := themeIndex(id)
	if err != nil {
		return err
	}
	a.applyTheme(index)
	return nil
}
func (a *App) applyTheme(index int) { a.themeIndex = index; a.palette = paletteFor(themes[index].id) }
func (a *App) openThemes() {
	a.themeOriginal = a.themeIndex
	a.themeOpen = true
	a.help = false
}
func (a *App) cancelThemes() { a.applyTheme(a.themeOriginal); a.themeOpen = false; a.themeNotice = "" }
func (a *App) commitTheme() {
	if err := saveTheme(a.opt.ConfigPath, themes[a.themeIndex].id); err != nil {
		a.themeNotice = "Could not save theme: " + err.Error()
		return
	}
	a.themeOpen = false
	a.themeNotice = ""
}
func (a *App) themeKey(e *tcell.EventKey) {
	switch e.Key() {
	case tcell.KeyEscape:
		a.cancelThemes()
	case tcell.KeyEnter:
		a.commitTheme()
	case tcell.KeyDown, tcell.KeyRight, tcell.KeyTab:
		a.applyTheme((a.themeIndex + 1) % len(themes))
	case tcell.KeyUp, tcell.KeyLeft, tcell.KeyBacktab:
		a.applyTheme((a.themeIndex + len(themes) - 1) % len(themes))
	case tcell.KeyCtrlL:
		a.screen.Sync()
	case tcell.KeyRune:
		r := unicode.ToLower(e.Rune())
		if r >= '1' && r <= '6' {
			a.applyTheme(int(r - '1'))
			return
		}
		switch r {
		case 'g':
			a.cycleGuide()
		case 't':
			a.cancelThemes()
		case 'q':
			a.quit = true
		}
	}
	if a.scene == "play" {
		if action, ok := a.bindings[key{e.Key(), unicode.ToLower(e.Rune())}]; ok && action == "pause" {
			a.input(action)
		}
	}
}
func (a *App) themeHit(id string) bool {
	if !strings.HasPrefix(id, "theme-choice:") {
		return false
	}
	i, err := strconv.Atoi(strings.TrimPrefix(id, "theme-choice:"))
	if err == nil && i >= 0 && i < len(themes) {
		a.applyTheme(i)
		a.commitTheme()
	}
	return true
}
func (a *App) themedBlock(x, y, cw, ch, kind int) {
	c := a.palette.colors[kind]
	back := a.palette.bg
	id := themes[a.themeIndex].id
	switch id {
	case "a", "d", "f":
		mark := "█"
		if id == "d" {
			mark = "⣿"
		}
		if id == "f" {
			mark = "▓"
		}
		for row := 0; row < ch; row++ {
			a.put(x, y+row, strings.Repeat(mark, cw), c, back, false)
		}
	case "b5", "b2", "b3":
		if ch == 1 {
			fill := shade(c, .25)
			left, right := shade(c, 1.25), shade(c, .55)
			bold := false
			if id == "b2" {
				fill = shade(c, .45)
				left = shade(c, 1.12)
				right = c
			}
			if id == "b3" {
				fill = shade(c, .12)
				left = c
				right = c
				bold = true
			}
			a.put(x, y, "◖", left, fill, bold)
			a.put(x+1, y, "◗", right, fill, bold)
			return
		}
		edge := "─"
		top, bottom := shade(c, 1.25), shade(c, .55)
		upper, lower := shade(c, .3), shade(c, .23)
		bold := false
		if id == "b2" {
			top = shade(c, 1.12)
			bottom = c
			upper = shade(c, .45)
			lower = upper
		}
		if id == "b3" {
			edge = "━"
			top = c
			bottom = c
			upper = shade(c, .12)
			lower = upper
			bold = true
		}
		a.put(x, y, "╭"+strings.Repeat(edge, cw-2)+"╮", top, upper, bold)
		for row := 1; row < ch-1; row++ {
			a.put(x, y+row, strings.Repeat(" ", cw), c, upper, false)
		}
		a.put(x, y+ch-1, "╰"+strings.Repeat(edge, cw-2)+"╯", bottom, lower, bold)
	}
}
func (a *App) drawThemes() {
	w, h := a.screen.Size()
	x, y := (w-64)/2, (h-20)/2
	a.hits = nil // The chooser owns mouse input until it is closed.
	a.screen.HideCursor()
	a.box(x, y, 64, 20, "THEME / LIVE PREVIEW")
	t := themes[a.themeIndex]
	a.put(x+3, y+2, "Choose your rendering", a.palette.bright, a.palette.surface, true)
	for i, t := range themes {
		label := fmt.Sprintf("%d  %-3s %s", i+1, strings.ToUpper(t.id), t.name)
		a.button(x+3, y+4+i, 32, label, fmt.Sprintf("theme-choice:%d", i), i == a.themeIndex)
	}
	a.preview(x+38, y+3, 22, 8, 4)
	a.put(x+38, y+11, "T / SAMPLE PIECE", a.palette.dim, a.palette.surface, false)
	a.wrap(x+3, y+12, 58, t.description, a.palette.dim)
	a.put(x+3, y+15, "1–6 / arrows preview · Enter saves · Esc cancels", a.palette.mint, a.palette.surface, false)
	hint := "G guide: " + a.effectiveGuide().label()
	if a.scene == "play" {
		hint += "  /  P pauses the match"
	}
	a.put(x+3, y+16, hint, a.palette.dim, a.palette.surface, false)
	notice := a.themeNotice
	if notice == "" {
		notice = a.guideNotice
	}
	if notice != "" {
		a.put(x+3, y+18, runewidth.Truncate(notice, 57, "…"), a.palette.colors[6], a.palette.surface, false)
	}
	a.button(x+3, y+17, 20, "Enter  Save theme", "theme-save", false)
	a.button(x+40, y+17, 20, "Esc  Cancel", "theme-cancel", false)
}

// Read the previous app's preferences until the first save creates the new
// location. Explicit test/session paths never fall back to a user's settings.
func readPreferenceData(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if !errors.Is(err, os.ErrNotExist) {
		return data, err
	}
	dir, dirErr := os.UserConfigDir()
	if dirErr != nil {
		return nil, err
	}
	if filepath.Clean(path) != filepath.Join(dir, "netris-rematch", "settings.json") {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "notris", "settings.json"))
}
