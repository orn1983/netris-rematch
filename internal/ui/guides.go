package ui

import (
	"encoding/json"
	"fmt"
	"strings"

	"netris-rematch/internal/game"
)

type guideMode uint8

const (
	guideFloor guideMode = iota
	guideGhost
	guideOff
)

func (g guideMode) id() string {
	switch g {
	case guideGhost:
		return "ghost"
	case guideOff:
		return "off"
	default:
		return "floor"
	}
}
func (g guideMode) label() string {
	switch g {
	case guideGhost:
		return "Ghost"
	case guideOff:
		return "Off"
	default:
		return "Floor"
	}
}
func parseGuide(value string) (guideMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "floor":
		return guideFloor, nil
	case "ghost":
		return guideGhost, nil
	case "off":
		return guideOff, nil
	}
	return guideFloor, fmt.Errorf("unknown guide %q", value)
}
func readGuide(path string) (guideMode, error) {
	data, err := readPreferenceData(path)
	if err != nil {
		return guideFloor, err
	}
	var p preferences
	if err := json.Unmarshal(data, &p); err != nil {
		return guideFloor, err
	}
	return parseGuide(p.Guide)
}
func saveGuide(path string, mode guideMode) error {
	return updatePreferences(path, func(p *preferences) { p.Guide = mode.id() })
}
func (a *App) initGuide() {
	a.guide = guideFloor
	if a.opt.ConfigPath != "" {
		if saved, err := readGuide(a.opt.ConfigPath); err == nil {
			a.guide = saved
		}
	}
}
func (a *App) cycleGuide() {
	if a.scene == "play" && a.state.Match.Legacy {
		if a.effectiveGuide() == guideFloor {
			a.guide = guideOff
		} else {
			a.guide = guideFloor
		}
	} else {
		a.guide = (a.guide + 1) % 3
	}
	a.guideNotice = ""
	if err := saveGuide(a.opt.ConfigPath, a.guide); err != nil {
		a.guideNotice = "Guide changed, but could not save: " + err.Error()
	}
}

// The original Netris guide marks only columns containing visible falling
// cells. It does not project the landing height or shape onto the stack.
func floorColumns(p game.Player, rows int) [game.Width]bool {
	var columns [game.Width]bool
	if p.Lost {
		return columns
	}
	for _, cell := range p.Piece.Cells() {
		if cell.Y >= 0 && cell.Y < rows && cell.X >= 0 && cell.X < game.Width {
			columns[cell.X] = true
		}
	}
	return columns
}
func (a *App) floorIndicator(x, y, cw, rows int, p game.Player) {
	mark := "╺" + strings.Repeat("━", cw-2) + "╸"
	if a.opt.ASCII {
		mark = strings.Repeat("=", cw)
	}
	c := a.palette.colors[p.Piece.Kind]
	for col, on := range floorColumns(p, rows) {
		if on {
			a.put(x+col*cw, y, mark, shade(c, 1.2), a.palette.bg, true)
		}
	}
}
