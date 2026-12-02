package netplay

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestLegacyPacketBoundsAndLayouts(t *testing.T) {
	for _, b := range [][]byte{{0, 13, 0, 3}, {0, 13, 0, 64}, {0, 20, 0, 4}, {0, 2, 0, 6, 0}} {
		if _, err := readLegacy(bytes.NewReader(b)); err == nil {
			t.Fatalf("accepted invalid frame %x", b)
		}
	}
	for _, w := range []legacyWords{{4, 0}, {8, 0}, {8, 4}} {
		got, version, err := versionWords(w.encode(1, 3))
		if err != nil || got != w || version != 3 {
			t.Fatalf("layout %+v: %v", w, err)
		}
	}
	if _, _, err := versionWords([]byte{0, 0, 0, 2, 0, 0, 0, 3}); err == nil {
		t.Fatal("wrong major version accepted")
	}
}

// The fixture writes bytes independently from the implementation's packet
// encoder and mirrors the original client's send-first negotiation sequence.
func fixtureWrite(c net.Conn, kind uint16, data []byte) error {
	b := make([]byte, 4+len(data))
	binary.BigEndian.PutUint16(b, kind)
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	copy(b[4:], data)
	_, err := c.Write(b)
	return err
}
func fixtureRead(c net.Conn, wanted uint16) (legacyPacket, error) {
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var h [4]byte
		if _, err := io.ReadFull(c, h[:]); err != nil {
			return legacyPacket{}, err
		}
		kind, n := binary.BigEndian.Uint16(h[:2]), int(binary.BigEndian.Uint16(h[2:]))-4
		if n < 0 || n > 60 {
			return legacyPacket{}, io.ErrUnexpectedEOF
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(c, b); err != nil {
			return legacyPacket{}, err
		}
		if kind == wanted {
			return legacyPacket{kind, b}, nil
		}
	}
}
func fixtureNegotiate(c net.Conn, w legacyWords, protocol uint32, interval uint32) error {
	if err := fixtureWrite(c, npVersion, w.encode(1, protocol)); err != nil {
		return err
	}
	if _, err := fixtureRead(c, npVersion); err != nil {
		return err
	}
	values := []uint32{4, 42}
	if protocol >= 3 {
		values = append(values, interval)
	}
	if err := fixtureWrite(c, npStart, w.encode(values...)); err != nil {
		return err
	}
	if _, err := fixtureRead(c, npStart); err != nil {
		return err
	}
	if err := fixtureWrite(c, npName, []byte("Netris\x00")); err != nil {
		return err
	}
	_, err := fixtureRead(c, npName)
	return err
}
func TestLegacyTCPWidthsRolesAndEvents(t *testing.T) {
	for _, w := range []legacyWords{{4, 0}, {8, 0}, {8, 4}} {
		for _, host := range []bool{true, false} {
			t.Run(strings.Join([]string{string(rune('0' + w.width)), string(rune('0' + w.offset)), map[bool]string{true: "host", false: "join"}[host]}, "-"), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				opt := LegacyOptions{Name: "Rematch", Seed: 42, SeedSet: true, Interval: 1}
				var session *Session
				var c net.Conn
				var err error
				if host {
					session, err = HostLegacy(ctx, "127.0.0.1:0", opt)
					if err != nil {
						t.Fatal(err)
					}
					c, err = net.Dial("tcp", session.Address)
				} else {
					ln, e := net.Listen("tcp", "127.0.0.1:0")
					if e != nil {
						t.Fatal(e)
					}
					defer ln.Close()
					session, err = JoinLegacy(ctx, ln.Addr().String(), opt)
					if err == nil {
						c, err = ln.Accept()
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				defer session.Close()
				if err := fixtureNegotiate(c, w, 3, 1000000); err != nil {
					t.Fatal(err)
				}
				st := waitState(t, session, func(s State) bool { return s.Connected })
				if !st.Match.Legacy || st.Player != 0 || st.Match.Players[0].Next != -1 {
					t.Fatal("legacy state/preview incorrect")
				}
				fixtureWrite(c, npNewPiece, []byte{0, 11})
				waitState(t, session, func(s State) bool { return s.Match.Players[1].Pieces == 1 })
				fixtureWrite(c, npPause, []byte{0, 1})
				waitState(t, session, func(s State) bool { return s.Match.Paused() })
				fixtureWrite(c, npGiveJunk, []byte{0, 4})
				p, err := fixtureRead(c, npInsertJunk)
				if err != nil || len(p.data) != 4 || binary.BigEndian.Uint16(p.data) != 4 {
					t.Fatal("garbage acknowledgement missing", err)
				}
				hole := int(binary.BigEndian.Uint16(p.data[2:]))
				st = waitState(t, session, func(s State) bool { return s.Match.Players[1].Sent == 4 })
				for y := range 4 {
					for x, v := range st.Match.Players[0].Board[y] {
						if (v == 0) != (x == hole) {
							t.Fatal("garbage board mismatch")
						}
					}
				}
				fixtureWrite(c, npEnd, nil)
				if _, err := fixtureRead(c, npEnd); err != nil {
					t.Fatal(err)
				}
				if host {
					fixtureWrite(c, npBye, nil)
				} else {
					if _, err := fixtureRead(c, npBye); err != nil {
						t.Fatal(err)
					}
				}
				st = waitState(t, session, func(s State) bool { return s.Match.Over })
				if st.Match.Winner != 0 {
					t.Fatal("wrong winner")
				}
			})
		}
	}
}
func TestLegacyOldProtocolAndMismatchedInterval(t *testing.T) {
	for _, protocol := range []uint32{2, 3} {
		ctx, cancel := context.WithCancel(context.Background())
		opt := LegacyOptions{Name: "Player", Seed: 42, SeedSet: true, Interval: .3}
		s, err := HostLegacy(ctx, "127.0.0.1:0", opt)
		if err != nil {
			t.Fatal(err)
		}
		c, err := net.Dial("tcp", s.Address)
		if err != nil {
			t.Fatal(err)
		}
		w := legacyWords{4, 0}
		if protocol == 2 {
			if err := fixtureNegotiate(c, w, 2, 0); err != nil {
				t.Fatal(err)
			}
			waitState(t, s, func(s State) bool { return s.Connected })
		} else {
			fixtureWrite(c, npVersion, w.encode(1, 3))
			fixtureRead(c, npVersion)
			fixtureWrite(c, npStart, w.encode(4, 42, 500000))
			select {
			case err := <-s.Errors:
				if !strings.Contains(err.Error(), "interval mismatch") {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("mismatch accepted")
			}
		}
		c.Close()
		s.Close()
		cancel()
	}
}
func TestLegacyCloseSendsEndExchange(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := HostLegacy(ctx, "127.0.0.1:0", LegacyOptions{Name: "Player", Seed: 42, SeedSet: true, Interval: .3})
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", s.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := fixtureNegotiate(c, legacyWords{4, 0}, 3, 300000); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, func(s State) bool { return s.Connected })
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	if _, err := fixtureRead(c, npEnd); err != nil {
		t.Fatal(err)
	}
	fixtureWrite(c, npEnd, nil)
	fixtureWrite(c, npBye, nil)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("close hung")
	}
}
