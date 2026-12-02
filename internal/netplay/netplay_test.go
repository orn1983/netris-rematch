package netplay

import (
	"context"
	"net"
	"netris-rematch/internal/game"
	"testing"
	"time"
)

func waitState(t *testing.T, s *Session, pred func(State) bool) State {
	t.Helper()
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	for {
		select {
		case st := <-s.States:
			if pred(st) {
				return st
			}
		case err := <-s.Errors:
			t.Fatal(err)
		case <-timer.C:
			t.Fatal("timed out waiting for state")
		}
	}
}
func TestTwoPeersAuthoritativeMatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host, err := Host(ctx, "127.0.0.1:0", "Host", 42, false, .3)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	waiting := waitState(t, host, func(s State) bool { return !s.Connected })
	if waiting.Match.Elapsed != 0 {
		t.Fatal("game started without peer")
	}
	guest, err := Join(ctx, host.Address, "Guest")
	if err != nil {
		t.Fatal(err)
	}
	defer guest.Close()
	hs := waitState(t, host, func(s State) bool { return s.Connected })
	gs := waitState(t, guest, func(s State) bool { return s.Connected })
	if hs.Player != 0 || gs.Player != 1 || hs.Match.Seed != gs.Match.Seed || hs.Names != gs.Names {
		t.Fatal("handshake mismatch")
	}
	if err := guest.Input(game.Pause); err != nil {
		t.Fatal(err)
	}
	waitState(t, host, func(s State) bool { return s.Match.Players[1].Paused })
	ps := waitState(t, guest, func(s State) bool { return s.Match.Paused() })
	time.Sleep(60 * time.Millisecond)
	frozen := waitState(t, host, func(s State) bool { return s.Match.Paused() })
	if frozen.Match.Elapsed != ps.Match.Elapsed {
		t.Fatal("pause not synchronized")
	}
	guest.Input(game.Pause)
	guest.Input(game.Left)
	waitState(t, host, func(s State) bool { return !s.Match.Paused() && s.Match.Players[1].Piece.X == 4 })
	guest.Input(game.Drop)
	waitState(t, host, func(s State) bool { return s.Match.Players[1].Pieces >= 2 })
	guest.Close()
	select {
	case <-host.Errors:
	case <-time.After(3 * time.Second):
		t.Fatal("disconnect not reported")
	}
}
func TestProtocolRejection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host, err := Host(ctx, "127.0.0.1:0", "Host", 1, false, .3)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	c, err := net.Dial("tcp", host.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	write(c, packet{Type: "hello", Version: 99})
	select {
	case <-host.Errors:
	case <-time.After(2 * time.Second):
		t.Fatal("bad protocol accepted")
	}
}
func TestAddress(t *testing.T) {
	for _, tt := range []struct{ in, want string }{{"localhost", "localhost:9284"}, {"localhost:1234", "localhost:1234"}, {"::1", "[::1]:9284"}, {"[::1]", "[::1]:9284"}} {
		if Address(tt.in, "9284") != tt.want {
			t.Fatal(tt)
		}
	}
}
