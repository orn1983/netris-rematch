package game

import "testing"

func TestCliffDropAfterSlidingOffLedge(t *testing.T) {
	for _, engine := range []string{"rematch", "legacy"} {
		for _, enabled := range []bool{false, true} {
			name := engine + "/gravity"
			if enabled {
				name = engine + "/cliff-drop"
			}
			t.Run(name, func(t *testing.T) {
				match := New(42, false, enabled, DefaultInterval)
				input := func(a Action) { match.Input(0, a) }
				if engine == "legacy" {
					legacy := NewLegacy(42, enabled, DefaultInterval)
					match, input = &legacy.Match, legacy.Input
				}
				p := &match.Players[0]
				p.Piece = Piece{Kind: 0, X: 4, Y: 10}
				p.Board[4][3] = 1
				input(Drop)
				if p.Piece.Y != 5 {
					t.Fatalf("first drop must land on the ledge, got row %d", p.Piece.Y)
				}
				input(Right)
				wantY := 5
				if enabled {
					wantY = 0
				}
				if p.Piece.X != 5 || p.Piece.Y != wantY || p.Pieces != 1 {
					t.Fatalf("unexpected piece after sliding: %+v, pieces spawned %d", p.Piece, p.Pieces)
				}
			})
		}
	}
}

func TestGhostAboveBackingBoard(t *testing.T) {
	p := Player{Piece: Piece{Kind: 0, Rotation: 1, X: 3, Y: Height + 20}}
	p.Board[Height-1][3] = 1
	if got := p.Ghost(); got.Y != Height+2 || got.X != 3 || got.Rotation != 1 {
		t.Fatalf("vertical piece should land immediately above the top row, got %+v", got)
	}
}
