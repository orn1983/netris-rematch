package game

import (
	"reflect"
	"testing"
)

func pumpLegacy(t *testing.T, a, b *LegacyGame) {
	t.Helper()
	for rounds := 0; rounds < 20; rounds++ {
		ae, be := a.Events(), b.Events()
		if len(ae)+len(be) == 0 {
			return
		}
		for _, e := range ae {
			if err := b.Receive(e); err != nil {
				t.Fatal(err)
			}
		}
		for _, e := range be {
			if err := a.Receive(e); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Fatal("event loop did not settle")
}
func assertLegacyMirrors(t *testing.T, a, b *LegacyGame) {
	t.Helper()
	for _, pair := range [][2]*Player{{&a.Match.Players[0], &b.Match.Players[1]}, {&b.Match.Players[0], &a.Match.Players[1]}} {
		if pair[0].Board != pair[1].Board || pair[0].Piece != pair[1].Piece {
			t.Fatal("peer board/piece diverged")
		}
	}
}
func TestLegacyNoLookaheadAndRemoteClock(t *testing.T) {
	l := NewLegacy(42, false, .3)
	p := &l.Match.Players[0]
	if p.Next != -1 || p.RNG != 4516 || p.Piece.Kind != 0 {
		t.Fatalf("first choice must consume exactly one original RNG draw: %+v", p)
	}
	l.Events()
	l.Receive(LegacyEvent{Type: LegacyNewPiece, Value: 11})
	remote := l.Match.Players[1].Piece
	l.Tick(.31)
	if l.Match.Players[1].Piece != remote {
		t.Fatal("remote gravity simulated without peer event")
	}
	l.Input(Drop)
	clock := p.Clock
	if p.Pieces != 1 || clock != 0 {
		t.Fatal("drop must wait for next gravity tick")
	}
	l.Tick(.31)
	if p.Pieces != 2 || p.Next != -1 {
		t.Fatal("legacy spawn generated a preview")
	}
}
func TestLegacyEventsMirrorMovesAndLocks(t *testing.T) {
	a, b := NewLegacy(42, true, .3), NewLegacy(42, true, .3)
	pumpLegacy(t, a, b)
	for i := 0; i < 180; i++ {
		if i%11 == 0 {
			a.Input(Left)
		}
		if i%19 == 0 {
			a.Input(Rotate)
		}
		if i%17 == 0 {
			b.Input(Right)
		}
		if i%23 == 0 {
			b.Input(Drop)
		}
		a.Tick(1.0 / 60)
		b.Tick(1.0 / 60)
		pumpLegacy(t, a, b)
		assertLegacyMirrors(t, a, b)
		if a.Match.Over || b.Match.Over {
			break
		}
	}
}
func TestLegacyClearGarbageAndFreezeOrdering(t *testing.T) {
	a, b := NewLegacy(42, false, .3), NewLegacy(42, false, .3)
	pumpLegacy(t, a, b)
	p := &a.Match.Players[0]
	p.Piece = Piece{Kind: 0, Rotation: 1, X: 4, Y: 2}
	for y := range 4 {
		for x := range Width {
			if x != 4 {
				p.Board[y][x] = 2
			}
		}
	}
	b.Match.Players[1] = *p
	a.Tick(.31)
	events := a.events
	if len(events) < 3 || events[0].Type != LegacyClear || events[1].Type != LegacyJunkRequest || events[1].Value != 4 || events[2].Type != LegacyNewPiece {
		t.Fatalf("wrong clear/attack/spawn order: %v", events)
	}
	pumpLegacy(t, a, b)
	assertLegacyMirrors(t, a, b)
	if a.Match.Players[0].Lines != 4 || a.Match.Players[0].Sent != 4 {
		t.Fatal("attack counters")
	}
	for y := range 4 {
		holes := 0
		for _, c := range b.Match.Players[0].Board[y] {
			if c == 0 {
				holes++
			}
		}
		if holes != 1 {
			t.Fatal("garbage did not have one aligned hole")
		}
	}
}
func TestLegacyPauseAndEnd(t *testing.T) {
	a, b := NewLegacy(42, false, .3), NewLegacy(42, false, .3)
	pumpLegacy(t, a, b)
	a.Input(Pause)
	pumpLegacy(t, a, b)
	before := a.Match
	a.Tick(1)
	if !reflect.DeepEqual(before, a.Match) {
		t.Fatal("pause changed match")
	}
	b.Input(Pause)
	pumpLegacy(t, a, b)
	a.Input(Pause)
	pumpLegacy(t, a, b)
	if !a.Match.Paused() || !b.Match.Paused() {
		t.Fatal("opponent pause released early")
	}
	b.Input(Pause)
	pumpLegacy(t, a, b)
	for x := range Width {
		a.Match.Players[0].Board[19][x] = 1
	}
	a.spawnLocal()
	pumpLegacy(t, a, b)
	if !a.Match.Over || a.Match.Winner != 1 || !b.Match.Over || b.Match.Winner != 0 {
		t.Fatal("top-out did not finish match")
	}
}
func TestLegacyAllShapeMappings(t *testing.T) {
	for i, p := range legacyShapes {
		if LegacyShapeNumber(p) != i {
			t.Fatal("shape map round trip")
		}
		l := NewLegacy(1, false, .3)
		if err := l.Receive(LegacyEvent{Type: LegacyNewPiece, Value: i}); err != nil {
			t.Fatal(err)
		}
		if got := l.Match.Players[1].Piece; got.Kind != p.Kind || got.Rotation != p.Rotation {
			t.Fatal("wrong network orientation")
		}
	}
}
