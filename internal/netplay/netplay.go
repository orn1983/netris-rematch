// Package netplay runs a server-authoritative, two-player Netris Rematch match over TCP.
// It uses a versioned Netris Rematch protocol, not the original Netris wire protocol.
package netplay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"

	"netris-rematch/internal/game"
)

const Protocol = 1
const maxPacket = 32 * 1024

type State struct {
	Match     game.Match
	Player    int
	Names     [2]string
	Connected bool
}
type packet struct {
	Type    string      `json:"type"`
	Version int         `json:"version,omitempty"`
	Name    string      `json:"name,omitempty"`
	Action  game.Action `json:"action,omitempty"`
	State   *State      `json:"state,omitempty"`
}
type Session struct {
	States  chan State
	Errors  chan error
	Address string
	cancel  context.CancelFunc
	done    <-chan struct{}
	input   func(game.Action) error
	once    sync.Once
}

func (s *Session) Close() {
	s.once.Do(func() {
		s.cancel()
		if s.done != nil {
			select {
			case <-s.done:
			case <-time.After(1500 * time.Millisecond):
			}
		}
	})
}
func (s *Session) Input(a game.Action) error { return s.input(a) }
func cleanName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
		if b.Len() >= 24 {
			break
		}
	}
	if b.Len() == 0 {
		return "Player"
	}
	return b.String()
}
func publish[T any](ch chan T, v T) {
	select {
	case ch <- v:
	default:
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- v:
		default:
		}
	}
}
func scanner(c net.Conn) *bufio.Scanner {
	s := bufio.NewScanner(c)
	s.Buffer(make([]byte, 4096), maxPacket)
	return s
}
func read(s *bufio.Scanner) (packet, error) {
	var p packet
	if !s.Scan() {
		if err := s.Err(); err != nil {
			return p, err
		}
		return p, io.EOF
	}
	err := json.Unmarshal(s.Bytes(), &p)
	return p, err
}
func write(c net.Conn, p packet) error {
	if err := c.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	return json.NewEncoder(c).Encode(p)
}
func session(ctx context.Context) (*Session, context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	return &Session{States: make(chan State, 1), Errors: make(chan error, 1), cancel: cancel}, ctx
}
func validAction(a game.Action) bool {
	switch a {
	case game.Left, game.Right, game.Rotate, game.Down, game.Drop, game.Pause, game.Faster, game.Restart:
		return true
	}
	return false
}
func (s *Session) report(ctx context.Context, err error) {
	if ctx.Err() == nil {
		publish(s.Errors, err)
	}
}

type command struct {
	player int
	action game.Action
}

// Host opens the listener immediately and starts the match only after a peer joins.
// Only this goroutine mutates Match; peers can submit actions, never board state.
func Host(parent context.Context, address, name string, seed int64, drop bool, interval float64) (*Session, error) {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	s, ctx := session(parent)
	s.Address = ln.Addr().String()
	commands := make(chan command, 128)
	s.input = func(a game.Action) error {
		if !validAction(a) {
			return errors.New("invalid action")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case commands <- command{0, a}:
			return nil
		default:
			return errors.New("input queue full")
		}
	}
	match := game.New(seed, true, drop, interval)
	names := [2]string{cleanName(name), "Waiting for player"}
	publish(s.States, State{Match: *match, Names: names})
	go func() { <-ctx.Done(); ln.Close() }()
	go func() {
		defer s.cancel()
		defer ln.Close()
		c, err := ln.Accept()
		if err != nil {
			s.report(ctx, err)
			return
		}
		defer c.Close()
		go func() { <-ctx.Done(); c.Close() }()
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		scan := scanner(c)
		hello, err := read(scan)
		if err != nil {
			s.report(ctx, fmt.Errorf("join handshake: %w", err))
			return
		}
		if hello.Type != "hello" || hello.Version != Protocol {
			_ = write(c, packet{Type: "incompatible", Version: Protocol})
			s.report(ctx, errors.New("incompatible Netris Rematch client"))
			return
		}
		_ = c.SetReadDeadline(time.Time{})
		ln.Close()
		names[1] = cleanName(hello.Name)
		outgoing := make(chan State, 1)
		lost := make(chan error, 2)
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case st := <-outgoing:
					st.Player = 1
					if err := write(c, packet{Type: "state", Version: Protocol, State: &st}); err != nil {
						publish(lost, err)
						return
					}
				}
			}
		}()
		go func() {
			// Bound input traffic to prevent a peer monopolizing simulation time.
			window := time.Now()
			count := 0
			for {
				p, err := read(scan)
				if err != nil {
					publish(lost, err)
					return
				}
				if time.Since(window) > time.Second {
					window = time.Now()
					count = 0
				}
				count++
				if count > 240 || p.Type != "input" || !validAction(p.Action) {
					publish(lost, errors.New("invalid peer input"))
					return
				}
				select {
				case commands <- command{1, p.Action}:
				case <-ctx.Done():
					return
				}
			}
		}()
		send := func() {
			st := State{Match: *match, Names: names, Connected: true}
			publish(s.States, st)
			publish(outgoing, st)
		}
		// Discard host input entered while waiting for a connection.
		for len(commands) > 0 {
			<-commands
		}
		send()
		ticker := time.NewTicker(time.Second / 60)
		defer ticker.Stop()
		frames := 0
		last := time.Now()
		accumulator := time.Duration(0)
		for {
			select {
			case <-ctx.Done():
				return
			case err := <-lost:
				s.report(ctx, fmt.Errorf("opponent disconnected: %w", err))
				return
			case cmd := <-commands:
				match.Input(cmd.player, cmd.action)
				send()
			case now := <-ticker.C:
				accumulator += now.Sub(last)
				last = now
				// Fixed simulation steps retain excess time after scheduler delays.
				for accumulator >= time.Second/60 {
					match.Tick(1.0 / 60)
					accumulator -= time.Second / 60
				}
				frames++
				if frames%2 == 0 {
					send()
				}
			}
		}
	}()
	return s, nil
}

// validateSnapshot checks the board and indices consumed by the renderer.
func validateSnapshot(st *State) error {
	if !st.Connected || !st.Match.Network || st.Match.Legacy {
		return errors.New("invalid match status")
	}
	for i, p := range &st.Match.Players {
		piece := p.Piece
		if piece.Kind < 0 || piece.Kind >= len(game.Shapes) ||
			piece.Rotation < 0 || piece.Rotation >= game.Rotations[piece.Kind] ||
			p.Next < 0 || p.Next >= len(game.Shapes) ||
			piece.X < 0 || piece.X >= game.Width || piece.Y < 0 || piece.Y > math.MaxInt-4 {
			return fmt.Errorf("invalid piece for player %d", i+1)
		}
		for _, row := range p.Board {
			for _, block := range row {
				if block > uint8(len(game.Shapes)+1) {
					return fmt.Errorf("invalid board cell for player %d", i+1)
				}
			}
		}
	}
	return nil
}

func Join(parent context.Context, address, name string) (*Session, error) {
	ctxDial, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctxDial, "tcp", address)
	if err != nil {
		return nil, err
	}
	s, ctx := session(parent)
	s.Address = c.RemoteAddr().String()
	out := make(chan game.Action, 128)
	s.input = func(a game.Action) error {
		if !validAction(a) {
			return errors.New("invalid action")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case out <- a:
			return nil
		default:
			return errors.New("input queue full")
		}
	}
	if err := write(c, packet{Type: "hello", Version: Protocol, Name: cleanName(name)}); err != nil {
		c.Close()
		s.Close()
		return nil, err
	}
	go func() { <-ctx.Done(); c.Close() }()
	go func() {
		defer s.Close()
		scan := scanner(c)
		_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
		for {
			p, err := read(scan)
			if err != nil {
				s.report(ctx, fmt.Errorf("connection lost: %w", err))
				return
			}
			if p.Type != "state" || p.Version != Protocol || p.State == nil || p.State.Player != 1 {
				s.report(ctx, errors.New("incompatible server response"))
				return
			}
			if err := validateSnapshot(p.State); err != nil {
				s.report(ctx, fmt.Errorf("invalid board snapshot: %w", err))
				return
			}
			// Keepalive snapshots arrive even while paused or after game over.
			_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
			publish(s.States, *p.State)
		}
	}()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case a := <-out:
				if err := write(c, packet{Type: "input", Action: a}); err != nil {
					s.report(ctx, err)
					s.Close()
					return
				}
			}
		}
	}()
	return s, nil
}

func Address(host, port string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port)
}
func LANAddresses(port string) []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			out = append(out, net.JoinHostPort(ipnet.IP.String(), port))
		}
	}
	if len(out) == 0 {
		out = []string{net.JoinHostPort("127.0.0.1", port)}
	}
	return out
}
