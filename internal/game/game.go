// Package game implements Netris 0.52's play rules independently of graphics
// and transport. Shape geometry and the random generator are adapted from
// Netris, Copyright (C) 1994-1996,1999 Mark H. Weaver. GPL-2.0-or-later.
package game

import "math"

const (
	Width           = 10
	Visible         = 20
	Height          = 64
	DefaultInterval = 0.3
)

type Point struct{ X, Y int }
type Piece struct{ Kind, Rotation, X, Y int }

// Boards use Netris coordinates: row zero is the bottom, Y increases upwards.
type Board [Height][Width]uint8
type Player struct {
	Board               Board
	Piece               Piece
	Next                int
	Lines, Sent, Pieces int
	Paused, Ready, Lost bool
	Interval            float64
	Clock               float64
	DropMode            bool
	RNG                 int64
	LastClear           int
	ClearSerial         int
}
type Match struct {
	Players         [2]Player
	Network         bool
	Legacy          bool
	Over            bool
	Winner          int // -1 until a network game has a winner
	Seed            int64
	Elapsed         float64
	DropEnabled     bool
	InitialInterval float64
	Round           int
}
type Action string

const (
	Left    Action = "left"
	Right   Action = "right"
	Rotate  Action = "rotate"
	Drop    Action = "drop"
	Down    Action = "down"
	Pause   Action = "pause"
	Faster  Action = "faster"
	Restart Action = "restart"
)

// Geometry follows the original command paths, including its rotation pivots.
var Shapes = buildShapes()
var Names = [7]string{"I", "O", "L", "J", "T", "S", "Z"}
var Rotations = [7]int{2, 1, 4, 4, 4, 2, 2}

func buildShapes() [7][4][4]Point {
	var shapes [7][4][4]Point
	paths := []string{"bp fpfpfp", "pflpflpflp", "rbpfpfplfp", "rbpfpfplfp", "pfpbrfpbbp", "bp fplfprfp", "bp fplfprfp"}
	for k, path := range paths {
		for r := 0; r < Rotations[k]; r++ {
			dir := r
			if k == 0 || k == 5 || k == 6 {
				dir = 1 - r
			} // right, down
			mirror := 1
			if k == 3 || k == 6 || k == 1 {
				mirror = -1
			}
			x, y, n := 0, 0, 0
			for _, c := range path {
				switch c {
				case 'l':
					dir = (dir + mirror + 4) % 4
				case 'r':
					dir = (dir - mirror + 4) % 4
				case 'f', 'b':
					d := 1
					if c == 'b' {
						d = -1
					}
					switch dir {
					case 0:
						y -= d
					case 1:
						x += d
					case 2:
						y += d
					case 3:
						x -= d
					}
				case 'p':
					shapes[k][r][n] = Point{x, y}
					n++
				}
			}
		}
	}
	return shapes
}
func (p Piece) Cells() [4]Point {
	var out [4]Point
	if p.Kind < 0 || p.Kind >= 7 {
		return out
	}
	for i, c := range Shapes[p.Kind][p.Rotation%Rotations[p.Kind]] {
		out[i] = Point{c.X + p.X, c.Y + p.Y}
	}
	return out
}
func (p *Player) random(n int) int {
	p.RNG = (p.RNG*31751 + 15437) % 32767
	return int(p.RNG % int64(n))
}
func (p *Player) choose() int { return p.random(32768) * 7 / 32768 }
func New(seed int64, network, drop bool, interval float64) *Match {
	if interval <= 0 || math.IsNaN(interval) || math.IsInf(interval, 0) {
		interval = DefaultInterval
	}
	seed = ((seed % 31751) + 31751) % 31751
	m := &Match{Network: network, Winner: -1, Seed: seed, DropEnabled: drop, InitialInterval: interval, Round: 1}
	for i := range m.Players {
		p := &m.Players[i]
		p.Interval = interval
		p.RNG = seed + 1
		p.Next = p.choose()
		p.spawn()
	}
	return m
}
func (p *Player) Fits(piece Piece) bool {
	for _, c := range piece.Cells() {
		if c.X < 0 || c.X >= Width || c.Y < 0 {
			return false
		}
		if c.Y < Height && p.Board[c.Y][c.X] != 0 {
			return false
		}
	}
	return true
}
func (p *Player) spawn() {
	p.Piece = Piece{Kind: p.Next, X: Width / 2, Y: Visible + 4}
	p.Next = p.choose()
	for {
		visible := false
		for _, c := range p.Piece.Cells() {
			if c.Y >= 0 && c.Y < Visible {
				visible = true
			}
		}
		if visible {
			break
		}
		p.Piece.Y--
	}
	p.Lost = !p.Fits(p.Piece)
	p.Pieces++
	p.DropMode = false
}
func (p *Player) move(x, y int) bool {
	n := p.Piece
	n.X += x
	n.Y += y
	if !p.Fits(n) {
		return false
	}
	p.Piece = n
	return true
}
func (p *Player) drop() bool {
	moved := false
	for p.move(0, -1) {
		moved = true
	}
	if moved {
		p.Clock = 0
	}
	return moved
}
func (p *Player) Ghost() Piece {
	n := p.Piece
	// Garbage can lift a piece above the backing board. Start with the
	// whole piece in empty space and skip the descent above the board.
	n.Y = min(n.Y, Height+4)
	for {
		next := n
		next.Y--
		if !p.Fits(next) {
			return n
		}
		n = next
	}
}
func Attack(lines int) int {
	switch lines {
	case 2:
		return 1
	case 3:
		return 2
	case 4:
		return 4
	}
	return 0
}
func (p *Player) Clear() int {
	to := 0
	for from := 0; from < Height; from++ {
		full := true
		for _, c := range p.Board[from] {
			if c == 0 {
				full = false
				break
			}
		}
		if !full {
			p.Board[to] = p.Board[from]
			to++
		}
	}
	count := Height - to
	for ; to < Height; to++ {
		p.Board[to] = [Width]uint8{}
	}
	return count
}
func (p *Player) InsertJunk(count, hole int) {
	if count < 1 || count > 4 || hole < 0 || hole >= Width {
		return
	}
	for y := Height - 1; y >= count; y-- {
		p.Board[y] = p.Board[y-count]
	}
	for y := 0; y < count; y++ {
		for x := 0; x < Width; x++ {
			p.Board[y][x] = 8
		}
		p.Board[y][hole] = 0
	}
	p.Piece.Y += count
}
func (m *Match) Paused() bool { return m.Players[0].Paused || (m.Network && m.Players[1].Paused) }
func (m *Match) Input(index int, a Action) {
	if index < 0 || index > 1 || (!m.Network && index == 1) {
		return
	}
	p := &m.Players[index]
	if a == Restart {
		if m.Network {
			if !m.Over {
				return
			}
			p.Ready = true
			if !m.Players[0].Ready || !m.Players[1].Ready {
				return
			}
		}
		round := m.Round + 1
		next := New(m.Seed+int64(round*7919), m.Network, m.DropEnabled, m.InitialInterval)
		next.Round = round
		*m = *next
		return
	}
	if m.Over {
		return
	}
	if a == Pause {
		p.Paused = !p.Paused
		return
	}
	if m.Paused() {
		return
	}
	switch a {
	case Left:
		p.move(-1, 0)
	case Right:
		p.move(1, 0)
	case Rotate:
		n := p.Piece
		n.Rotation = (n.Rotation + 1) % Rotations[n.Kind]
		if p.Fits(n) {
			p.Piece = n
		}
	case Down:
		p.move(0, -1) // A failed soft drop doesn't lock: only gravity does.
	case Drop:
		p.drop()
		p.DropMode = m.DropEnabled
	case Faster:
		if !m.Network {
			previous := p.Interval
			p.Interval = math.Max(1.0/120, p.Interval*0.8)
			p.Clock += p.Interval - previous // Preserve the current step's remaining time.
		}
	}
	if p.DropMode {
		p.drop()
	}
}
func (m *Match) Tick(dt float64) {
	if m.Over || m.Paused() || dt <= 0 {
		return
	}
	m.Elapsed += dt
	players := 1
	if m.Network {
		players = 2
	}
	// Both players receive the same simulation clock, independent of rendering.
	for i := 0; i < players; i++ {
		p := &m.Players[i]
		p.Clock += dt
		for p.Clock >= p.Interval && !m.Over {
			p.Clock -= p.Interval
			if p.move(0, -1) {
				continue
			}
			for _, c := range p.Piece.Cells() {
				if c.Y >= 0 && c.Y < Height {
					p.Board[c.Y][c.X] = uint8(p.Piece.Kind + 1)
				}
			}
			n := p.Clear()
			p.Lines += n
			p.LastClear = n
			if n > 0 {
				p.ClearSerial++
			}
			if m.Network {
				a := Attack(n)
				p.Sent += a
				if a > 0 {
					other := &m.Players[1-i]
					other.InsertJunk(a, other.random(Width))
				}
			}
			p.spawn()
			if p.Lost {
				m.Over = true
				if m.Network {
					m.Winner = 1 - i
				}
			}
		}
	}
}
