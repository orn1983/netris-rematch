package netplay

import (
	"testing"

	"netris-rematch/internal/game"
)

func TestValidateSnapshot(t *testing.T) {
	state := State{Match: *game.New(42, true, false, 0.3), Connected: true, Player: 1}
	// Block 8 represents garbage and may appear in either board.
	state.Match.Players[1].Board[0][0] = 8
	if err := validateSnapshot(&state); err != nil {
		t.Fatalf("valid match with garbage: %v", err)
	}
	for _, tc := range []struct {
		name   string
		change func(*State)
	}{
		{"not connected", func(s *State) { s.Connected = false }},
		{"legacy match", func(s *State) { s.Match.Legacy = true }},
		{"unknown next piece", func(s *State) { s.Match.Players[1].Next = -1 }},
		{"unknown active piece", func(s *State) { s.Match.Players[0].Piece.Kind = len(game.Shapes) }},
		{"invalid rotation", func(s *State) { s.Match.Players[0].Piece.Rotation = -1 }},
		{"unknown board cell", func(s *State) { s.Match.Players[1].Board[0][0] = 9 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := state
			tc.change(&snapshot)
			if err := validateSnapshot(&snapshot); err == nil {
				t.Fatal("invalid snapshot was accepted")
			}
		})
	}
}
