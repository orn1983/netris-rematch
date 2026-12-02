package netplay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"netris-rematch/internal/game"
)

type originalSnapshot struct {
	Boards [2][20][10]int
	Paused [2]bool
	Pieces int
}

func originalLatest(path string) (originalSnapshot, error) {
	file, err := os.Open(path)
	if err != nil {
		return originalSnapshot{}, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 8192), 1<<20)
	var last originalSnapshot
	found := false
	for scanner.Scan() {
		var snapshot originalSnapshot
		if json.Unmarshal(scanner.Bytes(), &snapshot) == nil {
			last = snapshot
			found = true
		}
	}
	if !found {
		return last, fmt.Errorf("no original board snapshot")
	}
	return last, nil
}
func originalBoard(p game.Player) [20][10]int {
	var out [20][10]int
	// Original block type -> Rematch kind, inverted here for comparison.
	color := [9]int{0, 2, 3, 4, 5, 1, 6, 7, 1}
	for y := range 20 {
		for x, c := range p.Board[y] {
			out[y][x] = color[c]
		}
	}
	if !p.Lost && p.Pieces > 0 {
		for _, c := range p.Piece.Cells() {
			if c.Y >= 0 && c.Y < 20 {
				out[c.Y][c.X] = -color[p.Piece.Kind+1]
			}
		}
	}
	return out
}
func TestLegacyOriginalNetris(t *testing.T) {
	binary := os.Getenv("NETRIS_TEST_BINARY")
	if binary == "" {
		t.Skip("set NETRIS_TEST_BINARY to run against an original Netris executable")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []bool{true, false} {
		t.Run(map[bool]string{true: "rematch-host", false: "netris-host"}[host], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			logPath := filepath.Join(t.TempDir(), "original.jsonl")
			observer, _ := filepath.Abs("testdata/netris_observer.py")
			terminal, _ := filepath.Abs("testdata/netris_terminal.py")
			opt := LegacyOptions{Name: "Rematch", Seed: 42, SeedSet: true, Interval: .15}
			var session *Session
			var address string
			if host {
				session, err = HostLegacy(ctx, "[::]:0", opt)
				if err != nil {
					t.Fatal(err)
				}
				address = session.Address
			} else {
				ln, e := net.Listen("tcp", "127.0.0.1:0")
				if e != nil {
					t.Fatal(e)
				}
				address = ln.Addr().String()
				ln.Close()
			}
			_, port, _ := net.SplitHostPort(address)
			args := []string{terminal, binary, observer, logPath, "-p", port, "-s", "42", "-i", "0.15"}
			if host {
				args = append(args, "-c", "localhost")
			} else {
				args = append(args, "-w")
			}
			process := exec.Command("python3", args...)
			input, e := process.StdinPipe()
			if e != nil {
				t.Fatal(e)
			}
			var output synchronizedOutput
			process.Stdout = &output
			process.Stderr = &output
			if e := process.Start(); e != nil {
				t.Fatal(e)
			}
			defer func() {
				if session != nil {
					session.Close()
				}
				io.WriteString(input, "{\"stop\":true}\n")
				input.Close()
				if e := process.Wait(); e != nil {
					t.Errorf("original process: %v\n%s", e, output.String())
				}
			}()
			if !host {
				deadline := time.Now().Add(4 * time.Second)
				for {
					session, err = JoinLegacy(ctx, address, opt)
					if err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("join original: %v\n%s", err, output.String())
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
			waitState(t, session, func(s State) bool { return s.Connected && s.Match.Players[1].Pieces > 0 })
			// Move, rotate, drop, and lock both real participants, then pause to inspect
			// all four board views (each player's own board and its peer's replica).
			for _, a := range []game.Action{game.Left, game.Rotate, game.Down, game.Drop} {
				session.Input(a)
			}
			io.WriteString(input, "{\"key\":\"lkm \"}\n")
			waitState(t, session, func(s State) bool { return s.Match.Players[0].Pieces >= 2 && s.Match.Players[1].Pieces >= 2 })
			session.Input(game.Pause)
			paused := waitState(t, session, func(s State) bool { return s.Match.Players[0].Paused })
			deadline := time.Now().Add(3 * time.Second)
			var snapshot originalSnapshot
			for {
				snapshot, err = originalLatest(logPath)
				if err == nil && snapshot.Paused[1] && reflect.DeepEqual(snapshot.Boards[0], originalBoard(paused.Match.Players[1])) && reflect.DeepEqual(snapshot.Boards[1], originalBoard(paused.Match.Players[0])) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("original board mismatch or missing pause: %v\noriginal=%+v\nlocal=%+v\npeer=%+v", err, snapshot, originalBoard(paused.Match.Players[0]), originalBoard(paused.Match.Players[1]))
				}
				time.Sleep(10 * time.Millisecond)
			}
			// Pause ownership is independent on both clients.
			io.WriteString(input, "{\"key\":\"p\"}\n")
			waitState(t, session, func(s State) bool { return s.Match.Players[1].Paused })
			session.Input(game.Pause)
			waitState(t, session, func(s State) bool { return !s.Match.Players[0].Paused && s.Match.Players[1].Paused })
			io.WriteString(input, "{\"key\":\"p\"}\n")
			waitState(t, session, func(s State) bool { return !s.Match.Paused() })
			// Play enough real pieces to exercise row clears and garbage as
			// well as the initial empty-board movement paths.
			var lastLocal, lastRemote int
			playDeadline := time.NewTimer(9 * time.Second)
			played := false
			for !played {
				select {
				case st := <-session.States:
					if st.Match.Over {
						t.Fatal("original match ended during validation")
					}
					if st.Match.Players[0].Lines > 0 && st.Match.Players[1].Lines > 0 && st.Match.Players[0].Sent+st.Match.Players[1].Sent > 0 {
						played = true
						break
					}
					local, remote := st.Match.Players[0], st.Match.Players[1]
					if local.Pieces > lastLocal {
						lastLocal = local.Pieces
						for _, action := range legacyPlan(local) {
							session.Input(action)
						}
					}
					if remote.Pieces > lastRemote {
						lastRemote = remote.Pieces
						var keys strings.Builder
						for _, action := range legacyPlan(remote) {
							switch action {
							case game.Left:
								keys.WriteByte('j')
							case game.Right:
								keys.WriteByte('l')
							case game.Rotate:
								keys.WriteByte('k')
							case game.Drop:
								keys.WriteByte(' ')
							}
						}
						command, _ := json.Marshal(map[string]string{"key": keys.String()})
						input.Write(append(command, '\n'))
					}
				case err := <-session.Errors:
					t.Fatal(err)
				case <-playDeadline.C:
					t.Fatal("real clients did not complete clears and a garbage attack")
				}
			}
			playDeadline.Stop()
			session.Input(game.Pause)
			verified := waitState(t, session, func(s State) bool { return s.Match.Players[0].Paused })
			deadline = time.Now().Add(3 * time.Second)
			for {
				for more := true; more; {
					select {
					case st := <-session.States:
						verified = st
					case e := <-session.Errors:
						t.Fatal(e)
					default:
						more = false
					}
				}
				snapshot, err = originalLatest(logPath)
				if err == nil && snapshot.Paused[1] && equivalentOriginal(snapshot.Boards[0], originalBoard(verified.Match.Players[1])) && equivalentOriginal(snapshot.Boards[1], originalBoard(verified.Match.Players[0])) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("board divergence after real clears and garbage: original own %s; original peer %s; pause=%v", originalDifference(snapshot.Boards[0], originalBoard(verified.Match.Players[1])), originalDifference(snapshot.Boards[1], originalBoard(verified.Match.Players[0])), snapshot.Paused)
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Logf("verified original-client row clears and garbage: local lines=%d, peer lines=%d, local sent=%d, peer sent=%d", verified.Match.Players[0].Lines, verified.Match.Players[1].Lines, verified.Match.Players[0].Sent, verified.Match.Players[1].Sent)
			session.Close()
			deadline = time.Now().Add(3 * time.Second)
			for {
				snapshot, err = originalLatest(logPath)
				if err == nil && snapshot.Pieces >= 2 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("original stopped observing before end")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if strings.Contains(output.String(), "negotiation failed") {
				t.Fatal(output.String())
			}
		})
	}
}

// A small deterministic placement heuristic drives normal legal input events;
// it does not inject board state or modify the original executable.
func legacyPlan(p game.Player) []game.Action {
	best := math.Inf(1)
	bestRotation, bestX := p.Piece.Rotation, p.Piece.X
	for rotation := 0; rotation < game.Rotations[p.Piece.Kind]; rotation++ {
		for x := 0; x < game.Width; x++ {
			candidate := p.Piece
			candidate.Rotation = rotation
			candidate.X = x
			if !p.Fits(candidate) {
				continue
			}
			for {
				next := candidate
				next.Y--
				if !p.Fits(next) {
					break
				}
				candidate = next
			}
			temp := p
			for _, cell := range candidate.Cells() {
				if cell.Y >= 0 && cell.Y < game.Height {
					temp.Board[cell.Y][cell.X] = uint8(candidate.Kind + 1)
				}
			}
			clears := temp.Clear()
			height, holes, bump := 0, 0, 0
			previous := 0
			for col := 0; col < game.Width; col++ {
				top := 0
				for y := game.Height - 1; y >= 0; y-- {
					if temp.Board[y][col] != 0 {
						top = y + 1
						break
					}
				}
				height += top
				for y := 0; y < top; y++ {
					if temp.Board[y][col] == 0 {
						holes++
					}
				}
				if col > 0 {
					bump += int(math.Abs(float64(top - previous)))
				}
				previous = top
			}
			score := float64(height)*.5 + float64(holes)*8 + float64(bump)*.35 - float64(clears*clears)*4
			if score < best {
				best = score
				bestRotation = rotation
				bestX = x
			}
		}
	}
	var actions []game.Action
	for n := 0; n < (bestRotation-p.Piece.Rotation+game.Rotations[p.Piece.Kind])%game.Rotations[p.Piece.Kind]; n++ {
		actions = append(actions, game.Rotate)
	}
	for x := p.Piece.X; x > bestX; x-- {
		actions = append(actions, game.Left)
	}
	for x := p.Piece.X; x < bestX; x++ {
		actions = append(actions, game.Right)
	}
	return append(actions, game.Drop)
}

// Original InsertJunk copies active cells through abs(GetBlock), temporarily
// dropping their "falling" sign. Compare the displayed board type/occupancy;
// the active-piece sign returns on its next movement.
func equivalentOriginal(a, b [20][10]int) bool {
	for y := range 20 {
		for x := range 10 {
			if int(math.Abs(float64(a[y][x]))) != int(math.Abs(float64(b[y][x]))) {
				return false
			}
		}
	}
	return true
}
func originalDifference(a, b [20][10]int) string {
	var out []string
	for y := range 20 {
		for x := range 10 {
			if a[y][x] != b[y][x] {
				out = append(out, fmt.Sprintf("(%d,%d) got %d expected %d", x, y, a[y][x], b[y][x]))
				if len(out) >= 12 {
					return strings.Join(out, "; ")
				}
			}
		}
	}
	return strings.Join(out, "; ")
}

type synchronizedOutput struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *synchronizedOutput) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}
func (b *synchronizedOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}
