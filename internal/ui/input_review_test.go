package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"netris-rematch/internal/game"
	"netris-rematch/internal/netplay"
)

func TestBracketedPasteOnlyEditsHostAddress(t *testing.T) {
	a, _ := testApp(t, 80, 24, false)
	a.handle(tcell.NewEventPaste(true))
	for _, r := range "1tqv" {
		a.handle(keyEvent(tcell.KeyRune, r))
	}
	a.handle(tcell.NewEventPaste(false))
	if a.scene != "menu" || a.quit || a.opt.Compat || a.themeOpen {
		t.Fatal("pasted text triggered a lobby shortcut")
	}

	a.handle(keyEvent(tcell.KeyRune, '3'))
	a.handle(keyEvent(tcell.KeyCtrlU, 0))
	a.handle(tcell.NewEventPaste(true))
	for _, r := range "Netris-Host:9284" {
		a.handle(keyEvent(tcell.KeyRune, r))
	}
	a.handle(keyEvent(tcell.KeyEnter, 0))
	a.handle(tcell.NewEventPaste(false))
	if a.address != "Netris-Host:9284" || !a.editing || a.joining {
		t.Fatalf("paste should fill the address and leave it open for review: %q", a.address)
	}

	a.handle(keyEvent(tcell.KeyEscape, 0))
	a.handle(keyEvent(tcell.KeyRune, '1'))
	before := a.solo.Players[0].Piece
	a.handle(tcell.NewEventPaste(true))
	a.handle(keyEvent(tcell.KeyRune, 'j'))
	a.handle(keyEvent(tcell.KeyRune, ' '))
	a.handle(tcell.NewEventPaste(false))
	if a.solo.Players[0].Piece != before {
		t.Fatal("pasted text moved the falling piece")
	}
	a.handle(keyEvent(tcell.KeyRune, 'j'))
	if a.solo.Players[0].Piece.X != before.X-1 {
		t.Fatal("keyboard movement should resume after paste")
	}
}

func TestLegacyGuestSeesConnectionStatusInCompactLayout(t *testing.T) {
	a, screen := testApp(t, 74, 24, false)
	a.scene = "play"
	a.state = netplay.State{Match: game.NewLegacy(42, false, 0.3).Match}
	a.address = "netris.local:9284"
	a.draw()
	if output := textScreen(screen); !strings.Contains(output, "CONNECTING") ||
		!strings.Contains(output, a.address) || strings.Contains(output, "Share the host address") {
		t.Fatalf("guest received incorrect connection instructions:\n%s", output)
	}

	a.disconnected = true
	a.message = "Interval mismatch"
	a.draw()
	if output := textScreen(screen); !strings.Contains(output, "DISCONNECTED") ||
		!strings.Contains(output, a.message) {
		t.Fatalf("connection error not visible in compact layout:\n%s", output)
	}
}
