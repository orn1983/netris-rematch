package netplay

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strings"
	"syscall"
	"time"

	"netris-rematch/internal/game"
)

const (
	npEnd uint16 = iota
	npGiveJunk
	npNewPiece
	npDown
	npLeft
	npRight
	npRotate
	npDrop
	npClear
	npInsertJunk
	npStart
	npName
	npPause
	npVersion
	npBye
)

type legacyPacket struct {
	kind uint16
	data []byte
}
type legacyRead struct {
	packet legacyPacket
	err    error
}

// Original releases used C long for "netint4". On 64-bit machines that
// produces padded eight-byte words. Match the peer's observed word layout.
type legacyWords struct{ width, offset int }

func (w legacyWords) encode(values ...uint32) []byte {
	b := make([]byte, w.width*len(values))
	for i, v := range values {
		binary.BigEndian.PutUint32(b[i*w.width+w.offset:], v)
	}
	return b
}
func (w legacyWords) decode(b []byte, count int) ([]uint32, error) {
	if len(b) != count*w.width {
		return nil, fmt.Errorf("unexpected Netris word payload size %d", len(b))
	}
	out := make([]uint32, count)
	for i := range out {
		out[i] = binary.BigEndian.Uint32(b[i*w.width+w.offset:])
	}
	return out, nil
}
func versionWords(b []byte) (legacyWords, uint32, error) {
	for _, w := range []legacyWords{{4, 0}, {8, 0}, {8, 4}} {
		values, err := w.decode(b, 2)
		if err == nil && values[0] == 1 && values[1] >= 1 && values[1] <= 3 {
			return w, values[1], nil
		}
	}
	return legacyWords{}, 0, fmt.Errorf("unsupported Netris version or word layout")
}
func readLegacy(r io.Reader) (legacyPacket, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return legacyPacket{}, err
	}
	kind, size := binary.BigEndian.Uint16(h[:2]), int(binary.BigEndian.Uint16(h[2:]))
	if kind > npBye || size < 4 || size >= 64 {
		return legacyPacket{}, fmt.Errorf("invalid Netris packet header (type %d, size %d)", kind, size)
	}
	p := legacyPacket{kind: kind, data: make([]byte, size-4)}
	_, err := io.ReadFull(r, p.data)
	return p, err
}
func writeLegacy(c net.Conn, p legacyPacket) error {
	if len(p.data)+4 >= 64 {
		return fmt.Errorf("Netris packet too large")
	}
	if err := c.SetWriteDeadline(time.Now().Add(750 * time.Millisecond)); err != nil {
		return err
	}
	b := make([]byte, 4+len(p.data))
	binary.BigEndian.PutUint16(b, p.kind)
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	copy(b[4:], p.data)
	for len(b) > 0 {
		n, err := c.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func shorts(values ...int) []byte {
	b := make([]byte, 2*len(values))
	for i, v := range values {
		binary.BigEndian.PutUint16(b[i*2:], uint16(v))
	}
	return b
}
func shortValues(b []byte, count int) ([]int, error) {
	if len(b) != count*2 {
		return nil, fmt.Errorf("invalid Netris event size")
	}
	out := make([]int, count)
	for i := range out {
		out[i] = int(binary.BigEndian.Uint16(b[i*2:]))
	}
	return out, nil
}
func legacyEventPacket(e game.LegacyEvent) legacyPacket {
	p := legacyPacket{kind: uint16(e.Type)}
	switch e.Type {
	case game.LegacyPause:
		p.kind = npPause
		p.data = shorts(e.Value)
	case game.LegacyNewPiece, game.LegacyJunkRequest:
		p.data = shorts(e.Value)
	case game.LegacyJunkInsert:
		p.data = shorts(e.Value, e.Column)
	}
	return p
}
func packetLegacyEvent(p legacyPacket) (game.LegacyEvent, error) {
	e := game.LegacyEvent{Type: game.LegacyEventType(p.kind)}
	count := 0
	switch p.kind {
	case npEnd, npDown, npLeft, npRight, npRotate, npDrop, npClear:
	case npGiveJunk, npNewPiece:
		count = 1
	case npInsertJunk:
		count = 2
	case npPause:
		e.Type = game.LegacyPause
		count = 1
	default:
		return e, fmt.Errorf("unexpected Netris gameplay packet %d", p.kind)
	}
	values, err := shortValues(p.data, count)
	if err != nil {
		return e, err
	}
	if count > 0 {
		e.Value = values[0]
	}
	if count > 1 {
		e.Column = values[1]
	}
	return e, nil
}

type LegacyOptions struct {
	Name     string
	Seed     int64
	SeedSet  bool
	Interval float64
	Drop     bool
}

func validateLegacy(opt LegacyOptions) error {
	if opt.SeedSet && (opt.Seed < 1 || opt.Seed > math.MaxInt32) {
		return fmt.Errorf("Netris compatibility requires -s between 1 and 2147483647, set identically by both players")
	}
	if math.IsNaN(opt.Interval) || math.IsInf(opt.Interval, 0) || opt.Interval < 1.0/120 || opt.Interval > 60 {
		return fmt.Errorf("invalid Netris gravity interval")
	}
	return nil
}
func legacyName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 32 || r > 126 {
			r = '?'
		}
		b.WriteByte(byte(r))
		if b.Len() == 15 {
			break
		}
	}
	if b.Len() == 0 {
		return "Player"
	}
	return b.String()
}
func legacyWaiting(opt LegacyOptions) State {
	m := game.Match{Network: true, Legacy: true, Winner: -1, InitialInterval: opt.Interval, Round: 1}
	for i := range m.Players {
		m.Players[i].Interval = opt.Interval
		m.Players[i].Next = -1
		m.Players[i].Lost = true
	}
	return State{Match: m, Names: [2]string{legacyName(opt.Name), "Waiting for Netris"}}
}
func legacySession(parent context.Context, address string, opt LegacyOptions) (*Session, context.Context, chan game.Action, chan struct{}) {
	s, ctx := session(parent)
	s.Address = address
	commands := make(chan game.Action, 128)
	done := make(chan struct{})
	s.done = done
	s.input = func(a game.Action) error {
		if !validAction(a) {
			return errors.New("invalid action")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case commands <- a:
			return nil
		default:
			return errors.New("input queue full")
		}
	}
	publish(s.States, legacyWaiting(opt))
	return s, ctx, commands, done
}
func HostLegacy(parent context.Context, address string, opt LegacyOptions) (*Session, error) {
	if err := validateLegacy(opt); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	s, ctx, commands, done := legacySession(parent, ln.Addr().String(), opt)
	go func() { <-ctx.Done(); ln.Close() }()
	go func() {
		defer close(done)
		defer s.cancel()
		defer ln.Close()
		c, err := ln.Accept()
		if err != nil {
			s.report(ctx, err)
			return
		}
		ln.Close()
		s.runLegacy(ctx, c, true, opt, commands)
	}()
	return s, nil
}
func JoinLegacy(parent context.Context, address string, opt LegacyOptions) (*Session, error) {
	if err := validateLegacy(opt); err != nil {
		return nil, err
	}
	dialCtx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	var c net.Conn
	var err error
	for {
		c, err = (&net.Dialer{}).DialContext(dialCtx, "tcp", address)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		select {
		case <-dialCtx.Done():
			return nil, fmt.Errorf("connect to Netris: %w", dialCtx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
	s, ctx, commands, done := legacySession(parent, c.RemoteAddr().String(), opt)
	go func() { defer close(done); defer s.cancel(); s.runLegacy(ctx, c, false, opt, commands) }()
	return s, nil
}
func receiveLegacy(ctx context.Context, in <-chan legacyRead) (legacyPacket, error) {
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return legacyPacket{}, ctx.Err()
	case <-timer.C:
		return legacyPacket{}, fmt.Errorf("Netris negotiation timed out; the opponent must use original Netris (use normal mode for another Rematch client)")
	case item := <-in:
		return item.packet, item.err
	}
}
func expectLegacy(ctx context.Context, in <-chan legacyRead, kind uint16) (legacyPacket, error) {
	p, err := receiveLegacy(ctx, in)
	if err != nil {
		return p, err
	}
	if p.kind != kind {
		return p, fmt.Errorf("Netris negotiation expected packet %d, received %d", kind, p.kind)
	}
	return p, nil
}
func negotiateLegacy(ctx context.Context, c net.Conn, in <-chan legacyRead, host bool, opt LegacyOptions) (int64, string, error) {
	// Netris sends its version immediately. Reading it before replying avoids
	// making a 64-bit original interpret a 32-bit version packet incorrectly.
	p, err := expectLegacy(ctx, in, npVersion)
	if err != nil {
		return 0, "", err
	}
	words, protocol, err := versionWords(p.data)
	if err != nil {
		return 0, "", err
	}
	if err := writeLegacy(c, legacyPacket{npVersion, words.encode(1, 3)}); err != nil {
		return 0, "", err
	}
	if protocol < 3 && math.Abs(opt.Interval-game.DefaultInterval) > 0.0000001 {
		return 0, "", fmt.Errorf("this Netris version requires the default 0.3-second interval")
	}
	flags := uint32(0)
	seed := uint32(time.Now().Unix())
	if opt.SeedSet {
		flags = 4
		seed = uint32(opt.Seed)
	}
	interval := uint32(math.Round(opt.Interval * 1e6))
	values := []uint32{flags, seed}
	if protocol >= 3 {
		values = append(values, interval)
	}
	if err := writeLegacy(c, legacyPacket{npStart, words.encode(values...)}); err != nil {
		return 0, "", err
	}
	p, err = expectLegacy(ctx, in, npStart)
	if err != nil {
		return 0, "", err
	}
	peer, err := words.decode(p.data, len(values))
	if err != nil {
		return 0, "", err
	}
	if peer[0]&4 != flags&4 {
		return 0, "", fmt.Errorf("Netris seed mismatch: either both players set -s, or neither does")
	}
	if opt.SeedSet && peer[1] != seed {
		return 0, "", fmt.Errorf("Netris seed mismatch: both players must use the same -s value")
	}
	if protocol >= 3 && peer[2] != interval {
		return 0, "", fmt.Errorf("Netris interval mismatch: both players must use the same -i value")
	}
	if !host {
		seed = peer[1]
	}
	if seed > math.MaxInt32 {
		return 0, "", fmt.Errorf("Netris peer supplied an unsupported seed")
	}
	name := append([]byte(legacyName(opt.Name)), 0)
	if err := writeLegacy(c, legacyPacket{npName, name}); err != nil {
		return 0, "", err
	}
	p, err = expectLegacy(ctx, in, npName)
	if err != nil {
		return 0, "", err
	}
	if len(p.data) < 1 || len(p.data) > 16 {
		return 0, "", fmt.Errorf("invalid Netris user name size")
	}
	peerName := legacyName(strings.SplitN(string(p.data), "\x00", 2)[0])
	return int64(seed), peerName, nil
}

// Netris's end/end/bye exchange is essential: old clients do not reliably
// handle a bare TCP EOF. This is also used when leaving a game from the UI.
func finishLegacy(c net.Conn, in <-chan legacyRead, host, sentEnd, gotEnd bool) {
	if !sentEnd {
		if writeLegacy(c, legacyPacket{kind: npEnd}) != nil {
			return
		}
	}
	if gotEnd && !host {
		_ = writeLegacy(c, legacyPacket{kind: npBye})
		return
	}
	timer := time.NewTimer(650 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return
		case item := <-in:
			if item.err != nil {
				return
			}
			switch item.packet.kind {
			case npEnd:
				gotEnd = true
				if !host {
					_ = writeLegacy(c, legacyPacket{kind: npBye})
					return
				}
			case npBye:
				return
			}
		}
	}
}
func (s *Session) runLegacy(ctx context.Context, c net.Conn, host bool, opt LegacyOptions, commands <-chan game.Action) {
	defer c.Close()
	ioCtx, stopIO := context.WithCancel(context.Background())
	defer stopIO()
	incoming := make(chan legacyRead, 64)
	go func() {
		for {
			p, err := readLegacy(c)
			select {
			case incoming <- legacyRead{p, err}:
			case <-ioCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	seed, name, err := negotiateLegacy(ctx, c, incoming, host, opt)
	if err != nil {
		s.report(ctx, err)
		finishLegacy(c, incoming, host, false, false)
		return
	}
	l := game.NewLegacy(seed, opt.Drop, opt.Interval)
	names := [2]string{legacyName(opt.Name), name}
	publishState := func() { publish(s.States, State{Match: l.Match, Names: names, Connected: true}) }
	sentEnd := false
	flush := func() error {
		for _, e := range l.Events() {
			if err := writeLegacy(c, legacyEventPacket(e)); err != nil {
				return err
			}
			if e.Type == game.LegacyEnd {
				sentEnd = true
			}
		}
		return nil
	}
	// Inputs entered before negotiation cannot move the first piece.
	for len(commands) > 0 {
		<-commands
	}
	if err := flush(); err != nil {
		s.report(ctx, err)
		return
	}
	publishState()
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	last := time.Now()
	acc := time.Duration(0)
	frames := 0
	for {
		select {
		case <-ctx.Done():
			finishLegacy(c, incoming, host, sentEnd, false)
			return
		case item := <-incoming:
			if item.err != nil {
				s.report(ctx, fmt.Errorf("Netris connection lost: %w", item.err))
				return
			}
			if item.packet.kind == npBye {
				s.report(ctx, errors.New("Netris connection closed without end-of-game exchange"))
				return
			}
			e, err := packetLegacyEvent(item.packet)
			if err != nil {
				s.report(ctx, err)
				finishLegacy(c, incoming, host, sentEnd, false)
				return
			}
			if err := l.Receive(e); err != nil {
				s.report(ctx, err)
				finishLegacy(c, incoming, host, sentEnd, false)
				return
			}
			if err := flush(); err != nil {
				s.report(ctx, err)
				return
			}
			publishState()
			if e.Type == game.LegacyEnd {
				finishLegacy(c, incoming, host, sentEnd, true)
				return
			}
		case action := <-commands:
			l.Input(action)
			if err := flush(); err != nil {
				s.report(ctx, err)
				return
			}
			publishState()
		case now := <-ticker.C:
			acc += now.Sub(last)
			last = now
			for acc >= time.Second/60 {
				l.Tick(1.0 / 60)
				acc -= time.Second / 60
			}
			if err := flush(); err != nil {
				s.report(ctx, err)
				return
			}
			frames++
			if frames%2 == 0 {
				publishState()
			}
		}
		if l.Match.Over {
			publishState()
			finishLegacy(c, incoming, host, sentEnd, false)
			return
		}
	}
}
