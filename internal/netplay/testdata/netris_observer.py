"""Observe the original Netris robot interface; forward ordinary keyboard moves."""
import json
import sys

boards = [[[0] * 10 for _ in range(20)] for _ in range(2)]
paused = [False, False]
pieces = 0
with open(sys.argv[1], "w", buffering=1) as log:
    print("Version 1", flush=True)
    for line in sys.stdin:
        fields = line.split()
        if not fields:
            continue
        event = fields[0]
        if event == "Exit":
            break
        if event == "NewPiece":
            pieces = int(fields[1])
        elif event == "RowUpdate":
            player, row = map(int, fields[1:3])
            if player < 2 and row < 20:
                boards[player][row] = list(map(int, fields[3:13]))
        elif event == "Pause":
            paused = [bool(int(v)) for v in fields[1:3]]
        elif event == "UserKey" and fields[2] in ("Left", "Right", "Rotate", "Drop", "Down", "Pause"):
            print(fields[2], pieces, flush=True)
        elif event == "TimeStamp":
            log.write(json.dumps({"boards": boards, "paused": paused, "pieces": pieces}) + "\n")
