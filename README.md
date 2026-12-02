# Netris Rematch

Netris Rematch is a terminal game written in Go and based on Mark H. Weaver’s Netris 0.52. Play solo, challenge another Rematch player over TCP, or host or join a match with an original Netris client. The game keeps the original rotations, drop-and-slide controls, and garbage rules. Choose from six themes and use the floor guide to line up pieces. Solo and standard multiplayer also offer a next-piece preview and an optional landing ghost.

![Netris Rematch title screen with solo, host, join, and appearance controls](docs/screenshots/lobby.png)

## Start playing

With **Go 1.25 or later** and Make installed, clone the repository and build the game from source.

```sh
git clone https://github.com/orn1983/netris-rematch.git
cd netris-rematch
make build
./bin/netris-rematch
```

`make build` creates the executable locally in `bin/`. Git ignores that directory. `make run` builds and launches the game, and `make clean` removes the generated executable.

Choose **Solo run**, **Host a match**, or **Join a friend** with the arrow keys and **Enter**, or press **1**, **2**, or **3**. Mouse selection works in compatible terminals.

`make install` builds and installs the game in `~/.local/bin`. If that directory is on your `PATH`, launch it with `netris-rematch`. To choose a different location, use `make install PREFIX=/usr/local` or `make install BINDIR=/your/bin`. For staged packages, set `DESTDIR`. `make uninstall` removes the installed executable with the same destination settings and keeps your saved preferences.

The minimum terminal size is **74 columns × 24 rows**. At **104 × 48** or larger, the board expands to more detailed tiles. If the terminal becomes too small, play pauses until it fits again. A UTF-8 terminal with truecolor gives the best result; `-ascii` and `-C` provide simpler display options.

![Solo game in the default Beveled Glass theme, with next-piece preview and floor guide](docs/screenshots/gameplay.png)

## Play another Rematch player

On the host machine:

```sh
./bin/netris-rematch -w -name Alice
```

On the joining machine, substitute the host's address:

```sh
./bin/netris-rematch -c HOST_ADDRESS -name Bob
```

Use **normal Rematch mode** when both players run Netris Rematch. The host runs the match, and both players receive the same game state. The next-piece preview is available to both players. Either player may pause; both must release their own pause to continue. After game over, press **N** to request a rematch. Your opponent sees the request on their game-over screen and can press **N** to start the next round.

The default port is **TCP 9284**. Use `-p PORT` on both machines to change it, or join `HOST_ADDRESS:PORT`. For a test on one computer, open two terminals and join `127.0.0.1`. LAN play works directly; internet play needs a reachable host port or a private VPN. Connections use plain TCP, with no account, relay, or matchmaking service.

## Play original Netris

Add **`-compat`**, or use **V** in the lobby to select the **NETRIS** network protocol before hosting or joining.

If the original Netris player hosts:

```sh
# Original Netris machine:
netris -w

# Netris Rematch machine:
./bin/netris-rematch -compat -c NETRIS_HOST
```

If Netris Rematch hosts:

```sh
# Netris Rematch machine:
./bin/netris-rematch -compat -w

# Original Netris machine:
netris -c REMATCH_HOST
```

Compatibility mode uses the original binary Netris protocol and recognizes both four-byte words and the padded eight-byte words used by 64-bit builds. Each client controls its own board and exchanges successful moves, new pieces, row clears, garbage, pause, and end-of-game events.

To keep the original rules fair:

- The **next-piece panel is hidden**, and future pieces are not drawn from the random generator ahead of time.
- **G** switches between the original-style floor indicator and no guide. The full landing ghost is unavailable in compatibility matches.
- Both players must use the same gravity interval. Leave `-i` unset for the standard **0.3 seconds**, or specify the same value on both machines.
- Leave `-s` unset unless both players deliberately choose the same positive seed. If one sets it, both must; compatibility seeds range from 1 to 2147483647.
- After a game, **N** reconnects for another round. The original player must also start another game or use their client's new-game key. Classic Netris does not have Rematch's shared ready-for-rematch exchange.

Themes and the blank board background remain available in compatibility mode. Saved theme and guide settings carry over from earlier Notris installations. A saved landing-ghost preference is shown as the floor indicator during a compatibility game without silently replacing that preference.

![Compatibility mode with no next-piece preview and an original Netris opponent](docs/screenshots/compatibility.png)

## Make it yours

Press **T** or **F2** to open the theme selector. Arrows or **1–6** preview a theme immediately; **Enter** saves it and **Esc** cancels the preview. Clicking a theme also selects and saves it.

| Theme | Rendering |
| --- | --- |
| **B5 — Beveled glass** | **Default:** light upper edges and shaded undersides |
| B2 — Soft fill | Brighter interiors with pale colored outlines |
| B3 — Bold edge | Heavy rounded rules and stronger silhouettes |
| A — Solid blocks | Flat blocks in seven colors |
| D — Dot matrix | Braille-dot texture |
| F — Amber phosphor | Warm amber palette and shaded characters |

![Theme selector with a live sample and all six themes](docs/screenshots/themes.png)

**G** cycles **Floor → Ghost → Off** in normal play. Floor is the default: colored segments along the bottom border mark the falling piece's visible columns, following Netris's `==` indicator. Ghost shows the piece at its projected landing position. Off hides both. Empty board areas stay blank in every mode.

Themes and guides are local preferences, so opponents can choose different displays. Your choices are saved between launches. In compatibility play, G cycles only Floor and Off.

Override the saved theme for one session with, for example:

```sh
./bin/netris-rematch -theme b2
./bin/netris-rematch -theme f
```

Preferences are stored in the platform's user configuration directory: `~/Library/Application Support/netris-rematch/settings.json` on macOS. Existing Notris preferences are read automatically until the first save creates the new location. `NETRIS_REMATCH_CONFIG` can select a separate preference file; the older `NOTRIS_CONFIG` override is also accepted.

## Controls

| Key | Action |
| --- | --- |
| Left / Right or J / L | Move sideways |
| Up or K | Rotate using the original pivot; no wall kicks |
| Space | Drop, then slide before the next gravity tick locks |
| Down or M | Move down one row |
| P | Pause / resume |
| F | Shorten gravity interval by 20%, solo only |
| S | Show / hide the opponent board |
| G | Cycle placement guides; Floor / Off in compatibility play |
| T or F2 | Select a theme |
| N | New solo run; request a Rematch round; reconnect after a compatibility game |
| V, in the lobby | Select Rematch or original Netris networking |
| ? or F1 | Show / hide controls |
| Ctrl+L | Redraw the terminal |
| Esc | Close a panel, cancel editing, or return to the lobby |
| Q / Ctrl+C | Quit |

In the address field, use **← / →** to move the cursor and **Home / End** to jump to either end. Typing or pasting inserts text at the cursor. **Backspace** and **Delete** remove characters, **Ctrl+U** clears the field, **Enter** connects, and **Esc** stops editing. Letter shortcuts remain ordinary text while editing. If T is remapped to a gameplay action, F2 still opens themes.

The original `-k` remapping supports a prefix of nine bindings: left, rotate, right, drop, down, spy, pause, faster, redraw. `^` prefixes a control character. The default is `-k 'jkl mspf^l'`. Arrow keys remain available; duplicate mappings are rejected. Key repeat follows the terminal's repeat rate.

## The original rules

Fit the seven shapes into complete horizontal rows. A blocked next-piece spawn ends the game. The board has 10 columns and 20 visible rows, with Netris's 64-row backing board.

In a two-player game, clearing **2 / 3 / 4** rows sends **1 / 2 / 4** junk rows. A single clear sends none. Each junk batch shares one empty column and immediately raises the board and active piece. The last surviving player wins.

After a hard drop, you can slide or rotate the piece until a gravity step fails and locks it. A failed soft drop leaves locking to gravity.

**Cliff drop** is off by default, as it was in original Netris. When you slide a dropped piece off a ledge, it falls at normal gravity speed. Enable cliff drop with **D** in the lobby or `-D` on the command line to make the piece drop immediately to the next surface.

Solo has no score or automatic speed increases. F shortens the step interval by 20% for the rest of the run; a new run resets the pace. A practical minimum interval of 1/120 second is enforced. There is no seven-bag, hold piece, wall kick, or combo bonus.

Normal Rematch mode adds next-piece lookahead, so its exact seeded sequence can differ from original Netris when garbage arrives. Compatibility mode consumes the original random stream only when a piece spawns or a garbage hole is selected.

## Command-line options

```text
-compat         Speak the original Netris protocol for host/join sessions
-w              Host a two-player network match
-c host[:port]  Join a host
-p port         TCP port (default 9284)
-name name      Name shown to the opponent
-s seed         Repeatable seed; compatibility requires both players to agree
-i seconds      Gravity interval (default 0.3)
-D              Cliff-drop mode
-theme id       b5 (default), b2, b3, a, d, or f
-k keys         Original Netris key remapping, including ^ notation
-ascii          ASCII borders and blocks
-C              Monochrome display
-R              Print rules and exit
-demo           Static terminal preview, not a playable game
```

The original external robot interface is not implemented in Rematch. Compatibility tests can nevertheless observe an original client's robot interface to verify its real board state.

## Development and verification

```sh
make check
make build
```

`make check` runs race-enabled tests and `go vet`. Tests cover original geometry, lock timing, RNG consumption without lookahead, event ordering, line compaction, garbage, pause ownership, rematches, both TCP protocols, packet bounds, 32/64-bit word layouts, terminal layouts, themes, guides, and saved preferences.

To run the optional interoperability test against an original Netris executable, with Python 3 available:

```sh
NETRIS_TEST_BINARY=/path/to/netris go test ./internal/netplay \
  -run TestLegacyOriginalNetris -v
```

That test runs the real original executable in a terminal, drives legal inputs through its robot interface, and compares both players' boards in both hosting directions. It also checks independent pause ownership and the classic end/end/bye shutdown exchange.

The engine lives in `internal/game`, network sessions in `internal/netplay`, and the terminal interface in `internal/ui`. Runtime graphics are terminal characters and colors; the screenshots use fixed demonstration positions.

## License and credits

**GPL-2.0-or-later**, see [LICENSE](LICENSE).

Shape command paths, spawn behavior, and the pseudorandom generator are adapted from Netris 0.52, Copyright (C) 1994–1996, 1999 Mark H. Weaver. Netris Rematch's engine, networking, and TUI are distributed under the same license. Dependencies retain their respective licenses.

References: [Netris manual](https://manpages.debian.org/testing/netris/netris.6.en.html), [original source archive](https://deb.debian.org/debian/pool/main/n/netris/netris_0.52.orig.tar.gz), [Debian maintenance patches](https://deb.debian.org/debian/pool/main/n/netris/netris_0.52-12.debian.tar.xz), [tcell](https://github.com/gdamore/tcell/tree/v2).
