package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"

	"netris-rematch/internal/game"
	"netris-rematch/internal/netplay"
)

func shade(c tcell.Color, f float64) tcell.Color {
	r, g, b := c.RGB()
	return tcell.NewRGBColor(int32(math.Min(255, float64(r)*f)), int32(math.Min(255, float64(g)*f)), int32(math.Min(255, float64(b)*f)))
}
func (a *App) style(fg, back tcell.Color, bold bool) tcell.Style {
	if a.opt.Mono {
		fg = tcell.ColorWhite
		back = tcell.ColorBlack
	}
	return tcell.StyleDefault.Foreground(fg).Background(back).Bold(bold)
}
func (a *App) put(x, y int, s string, fg, back tcell.Color, bold bool) {
	w, h := a.screen.Size()
	if y < 0 || y >= h {
		return
	}
	style := a.style(fg, back, bold)
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x >= 0 && x+rw <= w {
			a.canvas[y*w+x] = paintCell{r, style}
			if rw == 2 {
				a.canvas[y*w+x+1] = paintCell{0, style}
			}
		}
		x += rw
	}
}
func (a *App) fill(x, y, w, h int, c tcell.Color) {
	for yy := y; yy < y+h; yy++ {
		a.put(x, yy, strings.Repeat(" ", max(0, w)), c, c, false)
	}
}
func (a *App) rule(x, y, w int) {
	ch := "─"
	if a.opt.ASCII {
		ch = "-"
	}
	a.put(x, y, strings.Repeat(ch, max(0, w)), a.palette.grid, a.palette.bg, false)
}
func (a *App) box(x, y, w, h int, title string) {
	a.fill(x, y, w, h, a.palette.surface)
	corners := []string{"╭", "╮", "╰", "╯", "─", "│"}
	if a.opt.ASCII {
		corners = []string{"+", "+", "+", "+", "-", "|"}
	}
	a.put(x, y, corners[0]+strings.Repeat(corners[4], w-2)+corners[1], a.palette.grid, a.palette.bg, false)
	a.put(x, y+h-1, corners[2]+strings.Repeat(corners[4], w-2)+corners[3], a.palette.grid, a.palette.bg, false)
	for row := 1; row < h-1; row++ {
		a.put(x, y+row, corners[5], a.palette.grid, a.palette.bg, false)
		a.put(x+w-1, y+row, corners[5], a.palette.grid, a.palette.bg, false)
	}
	if title != "" {
		a.put(x+2, y, " "+title+" ", a.palette.mint, a.palette.bg, true)
	}
}
func (a *App) wrap(x, y, w int, str string, c tcell.Color) {
	for _, p := range strings.Split(str, "\n") {
		line := ""
		for _, word := range strings.Fields(p) {
			if runewidth.StringWidth(line+" "+word) > w && line != "" {
				a.put(x, y, line, c, a.backAt(x, y), false)
				y++
				line = word
			} else {
				if line != "" {
					line += " "
				}
				line += word
			}
		}
		a.put(x, y, line, c, a.backAt(x, y), false)
		y++
	}
}
func (a *App) button(x, y, w int, label, id string, selected bool) {
	fg, back := a.palette.bright, a.palette.surface
	if selected {
		fg, back = a.palette.bg, a.palette.mint
	}
	a.fill(x, y, w, 1, back)
	a.put(x+1, y, label, fg, back, true)
	a.hits = append(a.hits, hit{x, y, w, 1, id})
}
func (a *App) block(x, y, cw, ch, kind int, ghost bool) {
	c := a.palette.colors[kind]
	if ghost {
		mark := "░"
		if a.opt.ASCII {
			mark = ":"
		}
		for row := 0; row < ch; row++ {
			a.put(x, y+row, strings.Repeat(mark, cw), shade(c, .37), a.palette.bg, false)
		}
		return
	}
	if a.opt.ASCII {
		for row := 0; row < ch; row++ {
			a.put(x, y+row, "["+strings.Repeat("=", cw-2)+"]", c, a.palette.bg, true)
		}
		return
	}
	a.themedBlock(x, y, cw, ch, kind)
}
func (a *App) preview(x, y, w, h, kind int) {
	shape := game.Shapes[kind][0]
	minx, maxx, miny, maxy := 99, -99, 99, -99
	for _, p := range shape {
		minx = min(minx, p.X)
		maxx = max(maxx, p.X)
		miny = min(miny, p.Y)
		maxy = max(maxy, p.Y)
	}
	cw, ch := 2, 1
	if h >= 6 && w >= 18 {
		cw, ch = 4, 2
	}
	bx := x + (w-(maxx-minx+1)*cw)/2
	by := y + (h-(maxy-miny+1)*ch)/2
	for _, p := range shape {
		a.block(bx+(p.X-minx)*cw, by+(maxy-p.Y)*ch, cw, ch, kind, false)
	}
}
func (a *App) board(x, y, cw, ch, rows int, p game.Player, title string, guide guideMode) {
	w, h := game.Width*cw+2, rows*ch+2
	a.box(x, y, w, h, title)
	a.fill(x+1, y+1, w-2, h-2, a.palette.bg)
	for row := 0; row < rows; row++ {
		for col := range game.Width {
			xx, yy := x+1+col*cw, y+1+(rows-1-row)*ch
			if c := p.Board[row][col]; c > 0 {
				a.block(xx, yy, cw, ch, int(c-1), false)
			}
		}
	}
	if guide == guideGhost && !p.Lost {
		for _, c := range p.Ghost().Cells() {
			if c.Y >= 0 && c.Y < rows {
				a.block(x+1+c.X*cw, y+1+(rows-1-c.Y)*ch, cw, ch, p.Piece.Kind, true)
			}
		}
	}
	if !p.Lost {
		for _, c := range p.Piece.Cells() {
			if c.Y >= 0 && c.Y < rows {
				a.block(x+1+c.X*cw, y+1+(rows-1-c.Y)*ch, cw, ch, p.Piece.Kind, false)
			}
		}
	}
	if a.clearFlash > 0 && title == "YOU" {
		mark := "━"
		if a.opt.ASCII {
			mark = "="
		}
		a.put(x+1, y+h-1, strings.Repeat(mark, w-2), a.palette.mint, a.palette.bg, true)
	}
	if guide == guideFloor {
		a.floorIndicator(x+1, y+h-1, cw, rows, p)
	}
}

type layout struct {
	left, main, right, top, cw, ch, side, width int
	large                                       bool
}

func (a *App) layout() layout {
	w, h := a.screen.Size()
	l := layout{cw: 2, ch: 1, side: 20, width: 70}
	if w >= 104 && h >= 48 {
		l.cw = 4
		l.ch = 2
		l.side = 22
		l.width = 94
		l.large = true
	}
	l.left = (w - l.width) / 2
	l.main = l.left + l.side + 2
	l.right = l.main + game.Width*l.cw + 4
	l.top = max(1, (h-(game.Visible*l.ch+4))/2+1)
	return l
}
func (a *App) draw() {
	a.screen.SetStyle(a.style(a.palette.bright, a.palette.bg, false))
	w0, h0 := a.screen.Size()
	a.canvasW, a.canvasH = w0, h0
	if len(a.canvas) != w0*h0 {
		a.canvas = make([]paintCell, w0*h0)
	}
	for i := range a.canvas {
		a.canvas[i] = paintCell{' ', a.style(a.palette.bright, a.palette.bg, false)}
	}
	defer a.present()
	a.screen.HideCursor()
	a.hits = nil
	w, h := a.screen.Size()
	if w < 74 || h < 24 {
		a.put(2, 2, "netris rematch", a.palette.mint, a.palette.bg, true)
		a.wrap(2, 4, max(10, w-4), fmt.Sprintf("Resize to at least 74 × 24. Current terminal: %d × %d. Play pauses while the board cannot fit.", w, h), a.palette.bright)
		a.put(2, h-2, "Q / Ctrl+C  quit", a.palette.dim, a.palette.bg, false)
		return
	}
	if a.scene == "menu" {
		a.drawMenu()
	} else {
		a.drawPlay()
	}
	if a.help {
		a.drawHelp()
	}
	if a.themeOpen {
		a.drawThemes()
	}
}
func (a *App) drawMenu() {
	w, h := a.screen.Size()
	x := (w - 70) / 2
	top := max(1, (h-24)/2+1)
	if a.opt.ASCII {
		a.put(x+2, top+2, "NETRIS REMATCH", a.palette.bright, a.palette.bg, true)
	} else {
		for i, line := range []string{"█▄ █ █▀▀ ▀█▀ █▀▀▄ █ ▄▀▀", "█ ▀█ █▀   █  █▀▄  █  ▀▄", "▀  ▀ ▀▀▀  ▀  ▀  ▀ ▀ ▀▀ "} {
			a.put(x+2, top+2+i, line, a.palette.bright, a.palette.bg, true)
		}
	}
	a.put(x+2, top+5, "R E M A T C H", a.palette.mint, a.palette.bg, true)
	a.put(x+2, top+6, "T  Theme: "+strings.ToUpper(themes[a.themeIndex].id)+" / "+themes[a.themeIndex].name, a.palette.mint, a.palette.bg, false)
	a.hits = append(a.hits, hit{x + 2, top + 6, 37, 1, "themes"})
	a.put(x+2, top+7, "G  Guide: "+a.effectiveGuide().label(), a.palette.dim, a.palette.bg, false)
	a.hits = append(a.hits, hit{x + 2, top + 7, 37, 1, "guide"})
	for i, b := range []struct{ label, sub, id string }{{"1  Solo run", "Find your rhythm.", "solo"}, {"2  Host a match", "Bring a worthy rival.", "host"}, {"3  Join a friend", "Connect to their address.", "join"}} {
		row := top + 8 + i*2
		a.button(x+2, row, 32, b.label, b.id, i == a.selected)
		if i == a.selected {
			a.put(x+3, row+1, b.sub, a.palette.dim, a.palette.bg, false)
		}
	}
	a.put(x+2, top+15, "HOST ADDRESS", a.palette.dim, a.palette.bg, false)
	back := a.palette.surface
	if a.editing {
		back = a.palette.grid
	}
	a.fill(x+2, top+16, 32, 1, back)
	addr, cursorColumn := a.addressView(30)
	a.put(x+3, top+16, addr, a.palette.bright, back, false)
	a.hits = append(a.hits, hit{x + 2, top + 16, 32, 1, "join"})
	if a.editing {
		a.put(x+2, top+17, "← → edit · Enter connect · Ctrl+U clear", a.palette.mint, a.palette.bg, false)
		a.screen.ShowCursor(x+3+cursorColumn, top+16)
	} else if a.joining {
		a.put(x+2, top+17, "Connecting… Esc cancels", a.palette.mint, a.palette.bg, false)
	} else {
		mode := "off"
		if a.opt.DropMode {
			mode = "on"
		}
		a.put(x+2, top+18, "D  cliff drop: "+mode, a.palette.dim, a.palette.bg, false)
		a.hits = append(a.hits, hit{x + 2, top + 18, 32, 1, "dropmode"})
	}
	if a.message != "" && !a.joining {
		a.wrap(x+2, top+19, 34, a.message, a.palette.colors[6])
	}
	p := game.Player{}
	for row := 0; row < 6; row++ {
		for col := range game.Width {
			if col == 6 || (row > 2 && (col < row-2 || col > 12-row)) {
				continue
			}
			p.Board[row][col] = uint8(1 + (col/2+row)%7)
		}
	}
	p.Piece = game.Piece{Kind: 4, X: 5, Y: 11}
	a.board(x+44, top+2, 2, 1, 14, p, "THE NEXT RIVAL", a.guide)
	a.put(x+45, top+19, "Two boards.", a.palette.bright, a.palette.bg, true)
	protocol := "REMATCH"
	if a.opt.Compat {
		protocol = "NETRIS"
	}
	a.button(x+44, top+20, 24, "V  Network: "+protocol, "protocol", false)
	a.rule(x, h-2, 70)
	a.put(x, h-1, "↑↓ choose  Enter play  G guide  T theme  V protocol  Q quit", a.palette.dim, a.palette.bg, false)
}

// addressView keeps the insertion point within the visible field.
func (a *App) addressView(width int) (string, int) {
	if !a.editing {
		return runewidth.Truncate(a.address, width, "…"), 0
	}
	address := []rune(a.address)
	a.addressStart = min(a.addressStart, a.addressCursor)
	column := runewidth.StringWidth(string(address[a.addressStart:a.addressCursor]))
	for column > width {
		column -= runewidth.RuneWidth(address[a.addressStart])
		a.addressStart++
	}
	return runewidth.Truncate(string(address[a.addressStart:]), width, ""), column
}

func (a *App) drawPlay() {
	w, h := a.screen.Size()
	l := a.layout()
	m := &a.state.Match
	p := m.Players[a.state.Player]
	mode := "SOLO"
	if m.Network {
		mode = "NETWORK"
	}
	if a.opt.Demo {
		mode = "DEMO"
	}
	if m.Legacy {
		mode = "NETRIS"
	}
	a.put(l.left, max(0, l.top-2), "netris rematch", a.palette.mint, a.palette.bg, true)
	name := []rune(a.state.Names[a.state.Player])
	if len(name) > 12 {
		name = name[:12]
	}
	a.put(l.main, max(0, l.top-2), mode+" / "+string(name), a.palette.bright, a.palette.bg, false)
	a.button(l.right, max(0, l.top-2), 24, "T  Theme: "+strings.ToUpper(themes[a.themeIndex].id), "themes", false)
	guide := a.effectiveGuide()
	if m.Over {
		guide = guideOff
	}
	a.board(l.main, l.top, l.cw, l.ch, 20, p, "YOU", guide)
	stats := l.top + 1
	if !m.Legacy {
		nextH := 6
		if l.large {
			nextH = 10
		}
		a.box(l.left, l.top, l.side, nextH, "UP NEXT")
		a.preview(l.left+1, l.top+1, l.side-2, nextH-2, p.Next)
		stats = l.top + nextH + 1
	} else {
		a.put(l.left, l.top, "NETRIS COMPAT", a.palette.mint, a.palette.bg, true)
	}
	a.put(l.left+1, stats, "LINES", a.palette.dim, a.palette.bg, false)
	a.put(l.left+1, stats+1, fmt.Sprintf("%03d", p.Lines), a.palette.bright, a.palette.bg, true)
	a.put(l.left+11, stats, "PIECES", a.palette.dim, a.palette.bg, false)
	a.put(l.left+11, stats+1, fmt.Sprintf("%03d", max(0, p.Pieces-1)), a.palette.bright, a.palette.bg, true)
	a.rule(l.left, stats+3, l.side)
	a.put(l.left+1, stats+4, "GRAVITY", a.palette.dim, a.palette.bg, false)
	a.put(l.left+1, stats+5, fmt.Sprintf("%d ms", int(math.Round(p.Interval*1000))), a.palette.mint, a.palette.bg, true)
	seconds := int(m.Elapsed)
	a.put(l.left+1, stats+7, "TIME", a.palette.dim, a.palette.bg, false)
	a.put(l.left+1, stats+8, fmt.Sprintf("%02d:%02d", seconds/60, seconds%60), a.palette.bright, a.palette.bg, true)
	a.put(l.left+1, stats+10, "2 / 3 / 4 cleared", a.palette.dim, a.palette.bg, false)
	a.put(l.left+1, stats+11, "1 / 2 / 4 sent", a.palette.mint, a.palette.bg, false)
	if l.large {
		a.put(l.left+1, stats+15, "THE ORIGINAL RULES", a.palette.mint, a.palette.bg, true)
		a.wrap(l.left+1, stats+17, l.side-2, "Drop, then slide. The next gravity tick locks your piece.", a.palette.dim)
		a.wrap(l.left+1, stats+23, l.side-2, "No score. No automatic speed-ups. Find your own pace.", a.palette.dim)
	}
	if m.Network {
		a.drawOpponent(l, m)
	} else {
		a.box(l.right, l.top, 24, 22, "FIND YOUR FLOW")
		a.put(l.right+2, l.top+2, "Seven shapes.", a.palette.bright, a.palette.surface, true)
		a.put(l.right+2, l.top+3, "One open space.", a.palette.mint, a.palette.surface, true)
		a.wrap(l.right+2, l.top+6, 20, "The next piece is always visible.", a.palette.dim)
		a.wrap(l.right+2, l.top+10, 20, "F shortens the gravity interval by 20%.", a.palette.dim)
		a.wrap(l.right+2, l.top+15, 20, "A new run resets the pace.", a.palette.dim)
		a.put(l.right+2, l.top+19, "G guide: "+a.effectiveGuide().label(), a.palette.mint, a.palette.surface, false)
	}
	if l.large {
		a.button(l.right, l.top+25, 24, "P  Pause / resume", "pause", false)
		restart := "N  New run / rematch"
		if m.Legacy {
			restart = "N  Reconnect after game"
		}
		a.button(l.right, l.top+27, 24, restart, "restart", false)
		a.button(l.right, l.top+29, 24, "Esc  Back to lobby", "back", false)
		a.button(l.right, l.top+31, 24, "?  Controls", "help", false)
	}
	if h-2 > l.top+game.Visible*l.ch+1 {
		a.rule(max(0, (w-70)/2), h-2, 70)
	}
	a.put(max(0, (w-70)/2), h-1, "←→/JL move ↑/K rotate SPACE drop P pause G guide T theme ? help Q quit", a.palette.dim, a.palette.bg, false)
	title, notice, body := "", "", ""
	switch {
	case a.disconnected:
		title = "DISCONNECTED"
		body = "Esc returns to lobby"
	case !a.state.Connected:
		title = "WAITING FOR RIVAL"
		body = "Share the host address"
		if !a.lastWasHost {
			title = "CONNECTING"
			body = "Waiting for the host"
		}
	case m.Over:
		title = "RUN COMPLETE"
		body = "N starts a new run"
		if m.Network {
			title = "GOOD GAME"
			if m.Winner == a.state.Player {
				title = "YOU WIN"
			}
			switch {
			case m.Legacy:
				body = "N reconnects"
			case p.Ready:
				body = "Waiting for rival…"
			case m.Players[1-a.state.Player].Ready:
				notice = "Opponent is ready"
				body = "N: accept rematch"
			default:
				body = "N: request rematch"
			}
		}
	case m.Paused():
		title = "TAKE A BREATH"
		body = "P to resume"
		if m.Network && !p.Paused {
			body = "Opponent paused"
		}
	}
	if title != "" {
		bw := game.Width * l.cw
		x := l.main + 1
		y := l.top + 1 + 10*l.ch
		a.fill(x, y-2, bw, 5, a.palette.surface)
		a.put(x+max(0, (bw-runewidth.StringWidth(title))/2), y-1, title, a.palette.mint, a.palette.surface, true)
		if notice != "" {
			a.put(x+(bw-runewidth.StringWidth(notice))/2, y, notice, a.palette.bright, a.palette.surface, true)
		}
		a.put(x+max(0, (bw-runewidth.StringWidth(body))/2), y+1, body, a.palette.bright, a.palette.surface, false)
	}
}
func (a *App) drawOpponent(l layout, m *game.Match) {
	if a.disconnected {
		a.box(l.right, l.top, 24, 22, "CONNECTION")
		for i, line := range strings.Split(runewidth.Wrap(a.message, 20), "\n") {
			if i >= 18 {
				break
			}
			a.put(l.right+2, l.top+2+i, line, a.palette.colors[6], a.palette.surface, false)
		}
		return
	}
	if a.state.Connected && a.spy {
		a.board(l.right, l.top, 2, 1, 20, m.Players[1-a.state.Player], "OPPONENT", guideOff)
		if l.large {
			name := a.state.Names[1-a.state.Player]
			a.put(l.right, l.top+23, name, a.palette.bright, a.palette.bg, true)
			a.put(l.right, l.top+24, fmt.Sprintf("%d lines sent", m.Players[1-a.state.Player].Sent), a.palette.mint, a.palette.bg, false)
		}
	} else {
		a.box(l.right, l.top, 24, 22, "NETWORK / 1 VS 1")
		if a.state.Connected {
			a.put(l.right+2, l.top+8, "Spy view hidden", a.palette.bright, a.palette.surface, true)
			a.put(l.right+2, l.top+10, "S shows the rival", a.palette.dim, a.palette.surface, false)
		} else if !a.lastWasHost {
			a.put(l.right+2, l.top+2, "Joining the host", a.palette.bright, a.palette.surface, true)
			a.wrap(l.right+2, l.top+5, 20, a.address, a.palette.dim)
		} else {
			a.put(l.right+2, l.top+2, "Invite a friend.", a.palette.bright, a.palette.surface, true)
			invite := "Join another Rematch client at:"
			if m.Legacy {
				invite = "Connect original Netris to:"
			}
			a.wrap(l.right+2, l.top+5, 20, invite, a.palette.dim)
			for i, address := range netplay.LANAddresses(a.opt.Port) {
				if i > 2 {
					break
				}
				a.put(l.right+2, l.top+9+i*2, address, a.palette.mint, a.palette.surface, true)
			}
			a.wrap(l.right+2, l.top+16, 20, "Local: 127.0.0.1:"+a.opt.Port, a.palette.dim)
		}
	}
}
func (a *App) drawHelp() {
	w, h := a.screen.Size()
	x, y := (w-68)/2, (h-22)/2
	a.box(x, y, 68, 22, "CONTROLS / ? CLOSES")
	rows := [][2]string{{"← → / J L", "Move sideways"}, {"↑ / K", "Rotate; no wall kicks"}, {"SPACE", "Drop, then slide before gravity locks"}, {"↓ / M", "Move down one row"}, {"P", "Pause; both players must release their pause"}, {"F", "Shorten gravity interval by 20%, solo only"}, {"S", "Show / hide opponent"}, {"G", "Cycle floor indicator / ghost / off"}, {"N", "New solo run; both agree to network rematch"}, {"Esc / Q", "Back to lobby / quit"}, {"Ctrl+L", "Redraw terminal"}, {"T / F2", "Choose theme (saved between launches)"}}
	if a.state.Match.Legacy {
		rows[7][1] = "Floor indicator / off (Netris rules)"
		rows[8][1] = "Reconnect for the next Netris game"
	}
	for i, r := range rows {
		a.put(x+3, y+2+i, r[0], a.palette.mint, a.palette.surface, true)
		a.put(x+19, y+2+i, r[1], a.palette.bright, a.palette.surface, false)
	}
	a.wrap(x+3, y+15, 61, "Clear 2, 3, or 4 rows to send 1, 2, or 4 junk rows. Each batch shares one empty column. The last survivor wins.", a.palette.dim)
	a.put(x+3, y+19, "P pauses the match while you read this panel.", a.palette.mint, a.palette.surface, false)
}

// Only final changed cells reach tcell. Painting intermediate panel layers to
// the terminal directly would mark unchanged glyphs dirty every frame.
func (a *App) present() {
	for i, c := range a.canvas {
		if c.r == 0 {
			continue
		}
		if a.previousW != a.canvasW || len(a.previous) != len(a.canvas) || a.previous[i] != c {
			a.screen.SetContent(i%a.canvasW, i/a.canvasW, c.r, nil, c.style)
		}
	}
	a.previous, a.canvas = a.canvas, a.previous
	a.previousW = a.canvasW
}
func (a *App) backAt(x, y int) tcell.Color {
	if x < 0 || y < 0 || x >= a.canvasW || y >= a.canvasH {
		return a.palette.bg
	}
	_, back, _ := a.canvas[y*a.canvasW+x].style.Decompose()
	return back
}
