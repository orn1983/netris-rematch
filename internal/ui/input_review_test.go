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

func TestHostAddressEditsAtCursor(t *testing.T) {
	a, screen := testApp(t, 80, 24, false)
	a.address = "ts:9284"
	a.handle(keyEvent(tcell.KeyRune, '3'))
	a.draw()
	endX, endY, _ := screen.GetCursor()
	a.handle(keyEvent(tcell.KeyLeft, 0))
	a.draw()
	if x, y, visible := screen.GetCursor(); x != endX-1 || y != endY || !visible {
		t.Fatalf("left arrow did not move the visible cursor, got (%d, %d), visible=%v", x, y, visible)
	}

	for _, key := range []tcell.Key{tcell.KeyHome, tcell.KeyLeft, tcell.KeyBackspace2, tcell.KeyRight} {
		a.handle(keyEvent(key, 0))
	}
	a.handle(keyEvent(tcell.KeyRune, 'e'))
	if a.address != "tes:9284" {
		t.Fatalf("typing should insert before the cursor, got %q", a.address)
	}
	a.handle(keyEvent(tcell.KeyDelete, 0))
	a.handle(keyEvent(tcell.KeyBackspace2, 0))
	if a.address != "t:9284" {
		t.Fatalf("delete and backspace should edit around the cursor, got %q", a.address)
	}
	a.handle(tcell.NewEventPaste(true))
	for _, r := range "s.local" {
		a.handle(keyEvent(tcell.KeyRune, r))
	}
	a.handle(tcell.NewEventPaste(false))
	for _, key := range []tcell.Key{tcell.KeyEnd, tcell.KeyRight, tcell.KeyDelete} {
		a.handle(keyEvent(key, 0))
	}
	if a.address != "ts.local:9284" || a.addressCursor != len(a.address) {
		t.Fatalf("paste or end-of-field operation changed the address unexpectedly, got %q", a.address)
	}
}

func TestHostAddressScrollsToCursor(t *testing.T) {
	a, screen := testApp(t, 80, 24, false)
	start := "abc."
	end := "ts.net:9284"
	a.address = start + strings.Repeat("em", 18) + "." + end
	a.handle(keyEvent(tcell.KeyRune, '3'))
	a.draw()
	endX, _, _ := screen.GetCursor()
	if output := textScreen(screen); !strings.Contains(output, end) || strings.Contains(output, start) {
		t.Fatal("the end of the address should be visible on focus")
	}
	a.handle(keyEvent(tcell.KeyHome, 0))
	a.draw()
	homeX, _, visible := screen.GetCursor()
	if output := textScreen(screen); !visible || homeX >= endX || !strings.Contains(output, start) || strings.Contains(output, end) {
		t.Fatal("the beginning of the address should be visible after Home")
	}
	a.handle(keyEvent(tcell.KeyEnd, 0))
	a.draw()
	if x, _, visible := screen.GetCursor(); x != endX || !visible || !strings.Contains(textScreen(screen), end) {
		t.Fatal("the end of the address should be visible after End")
	}
}
