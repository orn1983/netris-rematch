package game

import "fmt"

// LegacyEvent describes a successful event in the original Netris peer-to-peer
// game. The transport maps these events to the original binary packet numbers.
type LegacyEventType uint8

const (
	LegacyEnd LegacyEventType = iota
	LegacyJunkRequest
	LegacyNewPiece
	LegacyDown
	LegacyLeft
	LegacyRight
	LegacyRotate
	LegacyDrop
	LegacyClear
	LegacyJunkInsert
	LegacyPause
)

type LegacyEvent struct {
	Type          LegacyEventType
	Value, Column int
}

var legacyShapes = [...]Piece{
	{Kind: 0}, {Kind: 0, Rotation: 1}, {Kind: 1},
	{Kind: 2}, {Kind: 2, Rotation: 1}, {Kind: 2, Rotation: 2}, {Kind: 2, Rotation: 3},
	{Kind: 3}, {Kind: 3, Rotation: 1}, {Kind: 3, Rotation: 2}, {Kind: 3, Rotation: 3},
	{Kind: 4}, {Kind: 4, Rotation: 1}, {Kind: 4, Rotation: 2}, {Kind: 4, Rotation: 3},
	{Kind: 5}, {Kind: 5, Rotation: 1}, {Kind: 6}, {Kind: 6, Rotation: 1},
}

func LegacyShapeNumber(p Piece) int {
	for i, s := range legacyShapes {
		if s.Kind == p.Kind && s.Rotation == p.Rotation {
			return i
		}
	}
	return -1
}

// LegacyGame simulates only the local player. The other board is updated
// exclusively by the opponent's ordered events, as in Netris 0.52.
type LegacyGame struct {
	Match                        Match
	events                       []LegacyEvent
	remoteHasPiece, remoteFrozen bool
}

func NewLegacy(seed int64, drop bool, interval float64) *LegacyGame {
	if interval <= 0 {
		interval = DefaultInterval
	}
	l := &LegacyGame{Match: Match{Network: true, Legacy: true, Winner: -1, Seed: seed, InitialInterval: interval, DropEnabled: drop, Round: 1}}
	for i := range l.Match.Players {
		p := &l.Match.Players[i]
		p.Interval = interval
		p.Next = -1
		p.Lost = true
	}
	local := &l.Match.Players[0]
	local.RNG = seed%31751 + 1
	l.spawnLocal()
	return l
}
func (l *LegacyGame) emit(t LegacyEventType, value, column int) {
	l.events = append(l.events, LegacyEvent{t, value, column})
}
func (l *LegacyGame) Events() []LegacyEvent { events := l.events; l.events = nil; return events }
func legacySpawn(p *Player, kind, rotation int) {
	p.Piece = Piece{Kind: kind, Rotation: rotation, X: Width / 2, Y: Visible + 4}
	p.Next = -1
	p.DropMode = false
	for {
		visible := false
		for _, c := range p.Piece.Cells() {
			if c.Y >= 0 && c.Y < Visible {
				visible = true
				break
			}
		}
		if visible {
			break
		}
		p.Piece.Y--
	}
	p.Lost = !p.Fits(p.Piece)
	p.Pieces++
}
func freezeLegacy(p *Player) {
	if p.Lost || p.Pieces == 0 {
		return
	}
	for _, c := range p.Piece.Cells() {
		if c.X >= 0 && c.X < Width && c.Y >= 0 && c.Y < Height {
			p.Board[c.Y][c.X] = uint8(p.Piece.Kind + 1)
		}
	}
}
func (l *LegacyGame) spawnLocal() {
	p := &l.Match.Players[0]
	legacySpawn(p, p.choose(), 0)
	if p.Lost {
		l.Match.Over = true
		l.Match.Winner = 1
		l.emit(LegacyEnd, 0, 0)
		return
	}
	l.emit(LegacyNewPiece, LegacyShapeNumber(p.Piece), 0)
}
func (l *LegacyGame) Input(a Action) {
	if l.Match.Over {
		return
	}
	p := &l.Match.Players[0]
	if a == Pause {
		p.Paused = !p.Paused
		v := 0
		if p.Paused {
			v = 1
		}
		l.emit(LegacyPause, v, 0)
		if p.DropMode && p.drop() {
			l.emit(LegacyDrop, 0, 0)
		}
		return
	}
	if l.Match.Paused() {
		return
	}
	switch a {
	case Left:
		if p.move(-1, 0) {
			l.emit(LegacyLeft, 0, 0)
		}
	case Right:
		if p.move(1, 0) {
			l.emit(LegacyRight, 0, 0)
		}
	case Down:
		if p.move(0, -1) {
			l.emit(LegacyDown, 0, 0)
		}
	case Rotate:
		n := p.Piece
		n.Rotation = (n.Rotation + 1) % Rotations[n.Kind]
		if p.Fits(n) {
			p.Piece = n
			l.emit(LegacyRotate, 0, 0)
		}
	case Drop:
		if p.drop() {
			l.emit(LegacyDrop, 0, 0)
		}
		p.DropMode = l.Match.DropEnabled
	}
	if p.DropMode && p.drop() {
		l.emit(LegacyDrop, 0, 0)
	}
}
func (l *LegacyGame) Tick(dt float64) {
	if l.Match.Over || l.Match.Paused() || dt <= 0 {
		return
	}
	l.Match.Elapsed += dt
	p := &l.Match.Players[0]
	p.Clock += dt
	for p.Clock >= p.Interval && !l.Match.Over {
		p.Clock -= p.Interval
		if p.move(0, -1) {
			l.emit(LegacyDown, 0, 0)
			continue
		}
		freezeLegacy(p)
		n := p.Clear()
		p.Lines += n
		p.LastClear = n
		if n > 0 {
			p.ClearSerial++
			l.emit(LegacyClear, 0, 0)
		}
		if attack := Attack(n); attack > 0 {
			p.Sent += attack
			l.emit(LegacyJunkRequest, attack, 0)
		}
		l.spawnLocal()
	}
}
func (l *LegacyGame) Receive(e LegacyEvent) error {
	p := &l.Match.Players[1]
	switch e.Type {
	case LegacyEnd:
		if !l.Match.Over {
			l.Match.Over = true
			l.Match.Winner = 0
			p.Lost = true
		}
		return nil
	case LegacyJunkRequest:
		if e.Value < 1 || e.Value > 4 {
			return fmt.Errorf("invalid garbage count %d", e.Value)
		}
		if l.Match.Over {
			return nil
		}
		local := &l.Match.Players[0]
		hole := local.random(Width)
		local.InsertJunk(e.Value, hole)
		p.Sent += e.Value
		l.emit(LegacyJunkInsert, e.Value, hole)
		return nil
	case LegacyPause:
		if e.Value != 0 && e.Value != 1 {
			return fmt.Errorf("invalid pause state")
		}
		p.Paused = e.Value != 0
		return nil
	case LegacyNewPiece:
		if e.Value < 0 || e.Value >= len(legacyShapes) {
			return fmt.Errorf("invalid shape number %d", e.Value)
		}
		if l.remoteHasPiece && !l.remoteFrozen {
			freezeLegacy(p)
		}
		s := legacyShapes[e.Value]
		legacySpawn(p, s.Kind, s.Rotation)
		l.remoteHasPiece = true
		l.remoteFrozen = false
		if p.Lost {
			return fmt.Errorf("opponent sent a blocked new piece")
		}
		return nil
	}
	if !l.remoteHasPiece {
		return fmt.Errorf("opponent event before first piece")
	}
	switch e.Type {
	case LegacyDown:
		if !p.move(0, -1) {
			return fmt.Errorf("opponent down event collided")
		}
	case LegacyLeft:
		if !p.move(-1, 0) {
			return fmt.Errorf("opponent left event collided")
		}
	case LegacyRight:
		if !p.move(1, 0) {
			return fmt.Errorf("opponent right event collided")
		}
	case LegacyRotate:
		n := p.Piece
		n.Rotation = (n.Rotation + 1) % Rotations[n.Kind]
		if !p.Fits(n) {
			return fmt.Errorf("opponent rotation collided")
		}
		p.Piece = n
	case LegacyDrop:
		p.drop()
	case LegacyClear:
		if !l.remoteFrozen {
			freezeLegacy(p)
			l.remoteFrozen = true
		}
		n := p.Clear()
		if n == 0 {
			return fmt.Errorf("opponent clear event without a full row")
		}
		p.Lines += n
		p.LastClear = n
		p.ClearSerial++
	case LegacyJunkInsert:
		if e.Value < 1 || e.Value > 4 || e.Column < 0 || e.Column >= Width {
			return fmt.Errorf("invalid inserted garbage")
		}
		p.InsertJunk(e.Value, e.Column)
	default:
		return fmt.Errorf("unsupported gameplay event")
	}
	return nil
}
