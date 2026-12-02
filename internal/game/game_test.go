package game

import (
	"reflect"
	"testing"
)

func TestOriginalShapes(t *testing.T) {
	for k := range 7 {
		for r := 0; r < Rotations[k]; r++ {
			seen := map[Point]bool{}
			for _, p := range Shapes[k][r] {
				seen[p] = true
			}
			if len(seen) != 4 {
				t.Fatalf("shape %d rotation %d: %v", k, r, Shapes[k][r])
			}
		}
	}
	if Shapes[0][0] != [4]Point{{-1, 0}, {0, 0}, {1, 0}, {2, 0}} {
		t.Fatal("original I pivot changed")
	}
	if Shapes[2][0] != [4]Point{{1, 0}, {0, 0}, {-1, 0}, {-1, -1}} {
		t.Fatal("original L orientation changed")
	}
}
func TestDropWaitsForGravity(t *testing.T) {
	m := New(42, false, false, .3)
	m.Input(0, Drop)
	if m.Players[0].Pieces != 1 {
		t.Fatal("drop locked")
	}
	m.Input(0, Left)
	m.Tick(.29)
	if m.Players[0].Pieces != 1 {
		t.Fatal("locked early")
	}
	m.Tick(.02)
	if m.Players[0].Pieces != 2 {
		t.Fatal("gravity failed to lock")
	}
}
func TestSoftDropDoesNotLock(t *testing.T) {
	m := New(42, false, false, .3)
	m.Input(0, Drop)
	for range 10 {
		m.Input(0, Down)
	}
	if m.Players[0].Pieces != 1 {
		t.Fatal("soft drop locked")
	}
}
func TestNoWallKicks(t *testing.T) {
	m := New(1, false, false, .3)
	p := &m.Players[0]
	p.Piece = Piece{Kind: 0, Rotation: 1, X: 0, Y: 10}
	m.Input(0, Rotate)
	if p.Piece.Rotation != 1 || p.Piece.X != 0 {
		t.Fatal("unexpected wall kick")
	}
}
func TestNextPreview(t *testing.T) {
	m := New(99, false, false, .3)
	next := m.Players[0].Next
	m.Input(0, Drop)
	m.Tick(.31)
	if m.Players[0].Piece.Kind != next {
		t.Fatal("preview not next piece")
	}
}
func TestJunkAlignedAndRaisesPiece(t *testing.T) {
	p := Player{Piece: Piece{Y: 12}}
	p.Board[0][0] = 2
	p.InsertJunk(4, 3)
	if p.Piece.Y != 16 || p.Board[4][0] != 2 {
		t.Fatal("junk failed to shift board and active piece")
	}
	for y := range 4 {
		for x := range Width {
			if (p.Board[y][x] == 0) != (x == 3) {
				t.Fatal("holes not aligned")
			}
		}
	}
}
func TestClearsAndAttack(t *testing.T) {
	for n, want := range []int{0, 0, 1, 2, 4} {
		if Attack(n) != want {
			t.Fatalf("%d lines", n)
		}
	}
	p := Player{}
	for y := range 4 {
		for x := range Width {
			p.Board[y][x] = 1
		}
	}
	p.Board[4][5] = 2
	if p.Clear() != 4 || p.Board[0][5] != 2 {
		t.Fatal("clear compression")
	}
}
func TestNetworkAttack(t *testing.T) {
	m := New(9, true, false, .3)
	p := &m.Players[0]
	p.Piece = Piece{Kind: 0, Rotation: 1, X: 4, Y: 2}
	for y := range 4 {
		for x := range Width {
			if x != 4 {
				p.Board[y][x] = 2
			}
		}
	}
	p.Clock = .29
	m.Tick(.02)
	if p.Lines != 4 || p.Sent != 4 {
		t.Fatalf("attack: %+v", p)
	}
	for y := range 4 {
		holes := 0
		for _, c := range m.Players[1].Board[y] {
			if c == 0 {
				holes++
			}
		}
		if holes != 1 {
			t.Fatal("garbage not delivered")
		}
	}
}
func TestPauseSpeedAndRematch(t *testing.T) {
	m := New(1, true, false, .3)
	m.Input(0, Pause)
	before := *m
	m.Tick(1)
	if !reflect.DeepEqual(before, *m) {
		t.Fatal("paused simulation changed")
	}
	m.Input(1, Pause)
	m.Input(0, Pause)
	if !m.Paused() {
		t.Fatal("peer pause lost")
	}
	m.Input(1, Pause)
	m.Input(0, Faster)
	if m.Players[0].Interval != .3 {
		t.Fatal("network speed changed")
	}
	m.Over = true
	m.Input(0, Restart)
	if !m.Over {
		t.Fatal("unilateral rematch")
	}
	m.Input(1, Restart)
	if m.Over || m.Round != 2 {
		t.Fatal("rematch failed")
	}
}
func TestDeterminism(t *testing.T) {
	a, b := New(7, true, true, .3), New(7, true, true, .3)
	for i := range 1000 {
		if i%17 == 0 {
			a.Input(i%2, Drop)
			b.Input(i%2, Drop)
		}
		a.Tick(1.0 / 60)
		b.Tick(1.0 / 60)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("not deterministic")
	}
}
func TestTopOutAndSoloSpeed(t *testing.T) {
	m := New(1, false, false, .3)
	m.Input(0, Faster)
	if m.Players[0].Interval != .24 {
		t.Fatal("speed increase")
	}
	p := &m.Players[0]
	for y := 18; y < Height; y++ {
		for x := range Width {
			p.Board[y][x] = 1
		}
	}
	p.spawn()
	if !p.Lost {
		t.Fatal("blocked spawn should lose")
	}
}
