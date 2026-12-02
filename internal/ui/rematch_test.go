package ui

import (
	"strings"
	"testing"

	"netris-rematch/internal/game"
	"netris-rematch/internal/netplay"
)

func TestGameOverShowsOpponentRematchRequest(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		requester     int
	}{
		{"host requests in compact layout", 74, 24, 0},
		{"guest requests in expanded layout", 112, 48, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, screen := testApp(t, tc.width, tc.height, false)
			match := game.New(42, true, false, game.DefaultInterval)
			match.Over, match.Winner = true, tc.requester
			a.scene = "play"
			a.state = netplay.State{Player: 1 - tc.requester, Connected: true, Match: *match}
			a.draw()
			if output := textScreen(screen); !strings.Contains(output, "N: request rematch") || strings.Contains(output, "Opponent is ready") {
				t.Fatal("expected the initial rematch prompt")
			}

			match.Input(tc.requester, game.Restart)
			a.state.Match = *match
			a.draw()
			if output := textScreen(screen); !strings.Contains(output, "Opponent is ready") || !strings.Contains(output, "N: accept rematch") || !strings.Contains(output, "GOOD GAME") {
				t.Fatal("expected the opponent's request and the match result")
			}

			a.state.Player = tc.requester
			a.draw()
			if output := textScreen(screen); !strings.Contains(output, "Waiting for rival") || strings.Contains(output, "Opponent is ready") {
				t.Fatal("expected the requester to see a waiting message")
			}

			match.Input(1-tc.requester, game.Restart)
			a.state.Match = *match
			a.draw()
			if output := textScreen(screen); strings.Contains(output, "N: accept rematch") || strings.Contains(output, "Waiting for rival") || strings.Contains(output, "Opponent is ready") {
				t.Fatal("rematch notification remained after the next round started")
			}
		})
	}
}
