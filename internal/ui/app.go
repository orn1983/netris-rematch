// Package ui provides the terminal interface. It never opens a graphical window.
package ui

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"netris-rematch/internal/game"
	"netris-rematch/internal/netplay"
)

type Options struct {
	Theme, ConfigPath           string
	Host                        bool
	Compat, SeedSet             bool
	Connect, Port, Name         string
	Seed                        int64
	Interval                    float64
	DropMode, Mono, ASCII, Demo bool
	Keys                        string
}
type key struct {
	code tcell.Key
	r    rune
}
type result struct {
	generation int
	session    *netplay.Session
	err        error
}
type hit struct {
	x, y, w, h int
	id         string
}
type paintCell struct {
	r     rune
	style tcell.Style
}

type App struct {
	lastWasHost                                           bool
	guide                                                 guideMode
	guideNotice                                           string
	palette                                               palette
	themeIndex, themeOriginal                             int
	themeOpen                                             bool
	themeNotice                                           string
	canvas, previous                                      []paintCell
	canvasW, canvasH, previousW                           int
	screen                                                tcell.Screen
	opt                                                   Options
	ctx                                                   context.Context
	cancel                                                context.CancelFunc
	scene                                                 string
	solo                                                  *game.Match
	state                                                 netplay.State
	session                                               *netplay.Session
	pending                                               chan result
	connectionCancel                                      context.CancelFunc
	generation                                            int
	joining, disconnected, spy, help, editing, autoPaused bool
	address, message                                      string
	addressCursor, addressStart                           int
	selected                                              int
	frame                                                 int
	bindings                                              map[key]game.Action
	hits                                                  []hit
	mouseDown, pasting                                    bool
	quit                                                  bool
	clearFlash                                            int
	lastClear, round                                      int
}

func defaultBindings() map[key]game.Action {
	return map[key]game.Action{
		{tcell.KeyRune, 'j'}: game.Left, {tcell.KeyRune, 'k'}: game.Rotate, {tcell.KeyRune, 'l'}: game.Right,
		{tcell.KeyRune, ' '}: game.Drop, {tcell.KeyRune, 'm'}: game.Down, {tcell.KeyRune, 's'}: "spy",
		{tcell.KeyRune, 'p'}: game.Pause, {tcell.KeyRune, 'f'}: game.Faster, {tcell.KeyCtrlL, 0}: "redraw",
	}
}
func bindings(remap string) (map[key]game.Action, error) {
	m := defaultBindings()
	order := []game.Action{game.Left, game.Rotate, game.Right, game.Drop, game.Down, "spy", game.Pause, game.Faster, "redraw"}
	tokens := []key{}
	runes := []rune(remap)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		k := key{tcell.KeyRune, unicode.ToLower(r)}
		if r == '^' {
			i++
			if i >= len(runes) {
				return nil, fmt.Errorf("-k: ^ must precede a control letter")
			}
			r = unicode.ToUpper(runes[i])
			if r < 'A' || r > '_' {
				return nil, fmt.Errorf("-k: invalid control character")
			}
			k = key{tcell.Key(r - 'A' + 1), 0}
		}
		tokens = append(tokens, k)
	}
	if len(tokens) > len(order) {
		return nil, fmt.Errorf("-k accepts at most 9 key bindings")
	}
	defaults := make(map[game.Action]key)
	for k, a := range m {
		defaults[a] = k
	}
	for i, k := range tokens {
		defaults[order[i]] = k
	}
	m = map[key]game.Action{}
	for a, k := range defaults {
		if _, exists := m[k]; exists {
			return nil, fmt.Errorf("-k contains duplicate key bindings")
		}
		m[k] = a
	}
	return m, nil
}
func New(screen tcell.Screen, opt Options) (*App, error) {
	m, err := bindings(opt.Keys)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{screen: screen, opt: opt, ctx: ctx, cancel: cancel, scene: "menu", spy: true, address: "127.0.0.1:" + opt.Port, pending: make(chan result, 1), bindings: m}
	if err := a.initTheme(); err != nil {
		cancel()
		return nil, err
	}
	a.initGuide()
	if opt.Demo {
		a.startSolo()
		a.populateDemo()
	}
	if opt.Host {
		a.host()
	}
	if opt.Connect != "" {
		a.address = netplay.Address(opt.Connect, opt.Port)
		a.join()
	}
	return a, nil
}
func (a *App) Close() { a.leave(); a.cancel() }
func (a *App) leave() {
	if a.themeOpen {
		a.cancelThemes()
	}
	a.generation++
	if a.connectionCancel != nil {
		a.connectionCancel()
		a.connectionCancel = nil
	}
	if a.session != nil {
		a.session.Close()
		a.session = nil
	}
	a.solo = nil
	a.joining = false
	a.editing = false
	a.disconnected = false
	a.help = false
	a.autoPaused = false
}
func (a *App) startSolo() {
	a.leave()
	a.solo = game.New(a.opt.Seed, false, a.opt.DropMode, a.opt.Interval)
	a.state = netplay.State{Match: *a.solo, Names: [2]string{a.opt.Name, ""}, Connected: true}
	a.scene = "play"
	a.message = ""
	a.lastClear = 0
	a.round = 1
}
func (a *App) host() {
	a.leave()
	ctx, cancel := context.WithCancel(a.ctx)
	a.connectionCancel = cancel
	a.lastWasHost = true
	var s *netplay.Session
	var err error
	if a.opt.Compat {
		s, err = netplay.HostLegacy(ctx, net.JoinHostPort("", a.opt.Port), a.legacyOptions())
	} else {
		s, err = netplay.Host(ctx, net.JoinHostPort("", a.opt.Port), a.opt.Name, a.opt.Seed, a.opt.DropMode, a.opt.Interval)
	}
	if err != nil {
		a.message = "Cannot host: " + err.Error()
		cancel()
		return
	}
	a.session = s
	a.state = <-s.States
	a.scene = "play"
	a.message = ""
	a.lastClear = 0
	a.round = 1
}
func (a *App) join() {
	if a.joining {
		return
	}
	a.leave()
	ctx, cancel := context.WithCancel(a.ctx)
	a.connectionCancel = cancel
	a.lastWasHost = false
	a.joining = true
	a.message = "Connecting…"
	generation := a.generation
	address := netplay.Address(strings.TrimSpace(a.address), a.opt.Port)
	legacyMode, legacyOptions, name := a.opt.Compat, a.legacyOptions(), a.opt.Name
	go func() {
		var s *netplay.Session
		var err error
		if legacyMode {
			s, err = netplay.JoinLegacy(ctx, address, legacyOptions)
		} else {
			s, err = netplay.Join(ctx, address, name)
		}
		if ctx.Err() != nil {
			if s != nil {
				s.Close()
			}
			return
		}
		select {
		case a.pending <- result{generation, s, err}:
		case <-ctx.Done():
			if s != nil {
				s.Close()
			}
		}
	}()
}
func (a *App) input(action game.Action) {
	if action == game.Restart && a.state.Match.Legacy && a.state.Match.Over {
		host := a.lastWasHost
		a.scene = "menu"
		if host {
			a.host()
		} else {
			a.join()
		}
		return
	}
	if a.disconnected || !a.state.Connected {
		return
	}
	if a.solo != nil {
		a.solo.Input(0, action)
		a.state.Match = *a.solo
	} else if a.session != nil {
		if err := a.session.Input(action); err != nil {
			a.message = err.Error()
		}
	}
}
func (a *App) update(dt float64) {
	a.frame++
	select {
	case r := <-a.pending:
		if r.generation != a.generation {
			if r.session != nil {
				r.session.Close()
			}
			break
		}
		a.joining = false
		if r.err != nil {
			a.message = "Could not connect: " + r.err.Error()
		} else {
			a.session = r.session
			a.scene = "play"
			a.state = netplay.State{Player: 1, Match: game.Match{Network: true}}
			a.message = ""
			a.lastClear = 0
			a.round = 1
		}
	default:
	}
	if a.session != nil {
		for more := true; more; {
			select {
			case s := <-a.session.States:
				a.state = s
			default:
				more = false
			}
		}
		select {
		case err := <-a.session.Errors:
			a.message = err.Error()
			a.disconnected = true
		default:
		}
	}
	w, h := a.screen.Size()
	small := w < 74 || h < 24
	if a.scene == "play" && a.state.Connected && !a.state.Match.Over && !a.disconnected {
		p := a.state.Match.Players[a.state.Player]
		if small && !a.autoPaused && !p.Paused {
			a.autoPaused = true
			a.input(game.Pause)
		} else if !small && a.autoPaused && p.Paused {
			a.autoPaused = false
			a.input(game.Pause)
		}
	}
	if a.solo != nil && !a.opt.Demo {
		a.solo.Tick(dt)
		a.state.Match = *a.solo
	}
	p := a.state.Match.Players[a.state.Player]
	if a.state.Match.Round != a.round {
		a.lastClear = 0
		a.round = a.state.Match.Round
	}
	if p.ClearSerial > a.lastClear {
		a.clearFlash = 12
		a.lastClear = p.ClearSerial
	}
	if a.clearFlash > 0 {
		a.clearFlash--
	}
}
func (a *App) handle(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventPaste:
		a.pasting = e.Start()
	case *tcell.EventResize:
		a.screen.Sync()
	case *tcell.EventMouse:
		buttons := e.Buttons()
		down := buttons&tcell.Button1 != 0
		if down && !a.mouseDown {
			x, y := e.Position()
			for _, h := range a.hits {
				if x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h {
					a.activate(h.id)
					break
				}
			}
		}
		a.mouseDown = down
	case *tcell.EventKey:
		if a.pasting {
			if a.scene == "menu" && a.editing && !a.themeOpen && e.Key() == tcell.KeyRune {
				a.insertAddressRune(e.Rune())
			}
			return
		}
		k, r := e.Key(), unicode.ToLower(e.Rune())
		if k == tcell.KeyCtrlC {
			a.quit = true
			return
		}
		if a.themeOpen {
			a.themeKey(e)
			return
		}
		if e.Key() == tcell.KeyF2 {
			a.openThemes()
			return
		}
		if a.scene == "play" && k == tcell.KeyRune && r == 't' {
			if _, bound := a.bindings[key{k, r}]; !bound {
				a.openThemes()
				return
			}
		}
		if a.scene == "menu" {
			a.menuKey(e)
			return
		}
		if k == tcell.KeyRune && r == 'q' {
			a.quit = true
			return
		}
		if k == tcell.KeyEscape {
			if a.help {
				a.help = false
				return
			}
			a.leave()
			a.scene = "menu"
			a.message = ""
			return
		}
		if k == tcell.KeyF1 || (k == tcell.KeyRune && r == '?') {
			a.help = !a.help
			return
		}
		if action, ok := a.bindings[key{k, r}]; ok {
			switch action {
			case "spy":
				a.spy = !a.spy
			case "redraw":
				a.screen.Sync()
			default:
				if !a.help || action == game.Pause {
					a.input(action)
				}
			}
			return
		}
		if a.help {
			return
		}
		switch k {
		case tcell.KeyLeft:
			a.input(game.Left)
		case tcell.KeyRight:
			a.input(game.Right)
		case tcell.KeyUp:
			a.input(game.Rotate)
		case tcell.KeyDown:
			a.input(game.Down)
		case tcell.KeyRune:
			switch r {
			case 'n':
				a.input(game.Restart)
			case 'g':
				a.cycleGuide()
			}
		}
	}
}
func (a *App) insertAddressRune(r rune) {
	if r < 32 || r >= 127 || len(a.address) >= 180 {
		return
	}
	address := []rune(a.address)
	a.address = string(address[:a.addressCursor]) + string(r) + string(address[a.addressCursor:])
	a.addressCursor++
}

func (a *App) deleteAddressRune(index int) {
	address := []rune(a.address)
	if index >= 0 && index < len(address) {
		a.address = string(address[:index]) + string(address[index+1:])
	}
}

func (a *App) menuKey(e *tcell.EventKey) {
	k, r := e.Key(), e.Rune()
	if a.editing {
		switch k {
		case tcell.KeyEscape:
			a.editing = false
		case tcell.KeyEnter:
			a.join()
		case tcell.KeyLeft:
			a.addressCursor = max(0, a.addressCursor-1)
		case tcell.KeyRight:
			a.addressCursor = min(utf8.RuneCountInString(a.address), a.addressCursor+1)
		case tcell.KeyHome, tcell.KeyCtrlA:
			a.addressCursor = 0
		case tcell.KeyEnd, tcell.KeyCtrlE:
			a.addressCursor = utf8.RuneCountInString(a.address)
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if a.addressCursor > 0 {
				a.addressCursor--
				a.deleteAddressRune(a.addressCursor)
			}
		case tcell.KeyDelete:
			a.deleteAddressRune(a.addressCursor)
		case tcell.KeyCtrlU:
			a.address = ""
			a.addressCursor, a.addressStart = 0, 0
		case tcell.KeyRune:
			a.insertAddressRune(r)
		}
		return
	}
	switch k {
	case tcell.KeyEscape:
		if a.joining {
			a.leave()
			a.message = ""
		}
	case tcell.KeyUp:
		a.selected = (a.selected + 2) % 3
	case tcell.KeyDown, tcell.KeyTab:
		a.selected = (a.selected + 1) % 3
	case tcell.KeyEnter:
		a.activate([]string{"solo", "host", "join"}[a.selected])
	case tcell.KeyRune:
		switch unicode.ToLower(r) {
		case 'v':
			a.toggleCompat()
		case 'g':
			a.cycleGuide()
		case 't':
			a.openThemes()
		case 'q':
			a.quit = true
		case '1':
			a.startSolo()
		case '2', 'h':
			a.host()
		case '3', 'c':
			a.activate("join")
		case 'd':
			a.opt.DropMode = !a.opt.DropMode
		case 'a':
			a.opt.ASCII = !a.opt.ASCII
		}
	}
}
func (a *App) activate(id string) {
	if a.themeHit(id) {
		return
	}
	switch id {
	case "protocol":
		a.toggleCompat()
	case "guide":
		a.cycleGuide()
	case "themes":
		a.openThemes()
	case "theme-save":
		a.commitTheme()
	case "theme-cancel":
		a.cancelThemes()
	case "solo":
		a.startSolo()
	case "host":
		a.host()
	case "join":
		if !a.joining && !a.editing {
			a.editing = true
			a.selected = 2
			a.addressCursor = utf8.RuneCountInString(a.address)
			a.addressStart = 0
		}
	case "connect":
		a.join()
	case "pause":
		a.input(game.Pause)
	case "restart":
		a.input(game.Restart)
	case "back":
		a.leave()
		a.scene = "menu"
		a.message = ""
	case "help":
		a.help = !a.help
	case "dropmode":
		a.opt.DropMode = !a.opt.DropMode
	}
}
func (a *App) Run(ctx context.Context) error {
	events := make(chan tcell.Event, 32)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			ev := a.screen.PollEvent()
			if ev == nil {
				return
			}
			select {
			case events <- ev:
			case <-done:
				return
			}
		}
	}()
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	last := time.Now()
	acc := time.Duration(0)
	a.draw()
	a.screen.Show()
	for !a.quit {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-events:
			a.handle(ev)
			a.draw()
			a.screen.Show()
		case now := <-ticker.C:
			acc += now.Sub(last)
			last = now
			for acc >= time.Second/60 {
				a.update(1.0 / 60)
				acc -= time.Second / 60
			}
			a.draw()
			a.screen.Show()
		}
	}
	return nil
}
func (a *App) populateDemo() {
	p := &a.solo.Players[0]
	for y := 0; y < 6; y++ {
		for x := range game.Width {
			if x == 6 || (y > 2 && (x < y-2 || x > 12-y)) {
				continue
			}
			p.Board[y][x] = uint8(1 + (x/2+y)%7)
		}
	}
	p.Piece = game.Piece{Kind: 4, X: 5, Y: 13}
	p.Next = 0
	p.Lines = 18
	a.state.Match = *a.solo
}

func (a *App) legacyOptions() netplay.LegacyOptions {
	return netplay.LegacyOptions{Name: a.opt.Name, Seed: a.opt.Seed, SeedSet: a.opt.SeedSet, Interval: a.opt.Interval, Drop: a.opt.DropMode}
}
func (a *App) toggleCompat() {
	if a.scene != "menu" {
		return
	}
	if a.joining {
		a.leave()
		a.message = ""
	}
	a.opt.Compat = !a.opt.Compat
}
func (a *App) effectiveGuide() guideMode {
	if a.scene == "play" && a.state.Match.Legacy && a.guide == guideGhost {
		return guideFloor
	}
	return a.guide
}
