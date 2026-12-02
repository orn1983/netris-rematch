"""Run a real original Netris process in a PTY for optional integration tests."""
import fcntl
import json
import os
import pty
import selectors
import shlex
import signal
import struct
import subprocess
import sys
import termios
import time

binary, observer, logfile = sys.argv[1:4]
master, slave = pty.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 100, 0, 0))


def setup():
    os.setsid()
    fcntl.ioctl(0, termios.TIOCSCTTY, 0)


env = dict(os.environ, TERM="xterm-256color", LOGNAME="Original", USER="Original")
robot = shlex.join([sys.executable, observer, logfile])
process = subprocess.Popen(
    [binary] + sys.argv[4:] + ["-r", robot], stdin=slave, stdout=slave,
    stderr=slave, env=env, preexec_fn=setup,
)
os.close(slave)
selector = selectors.DefaultSelector()
selector.register(master, selectors.EVENT_READ, "terminal")
selector.register(sys.stdin, selectors.EVENT_READ, "control")
last_output = b""
stopping = False
deadline = None
try:
    while process.poll() is None:
        for key, _ in selector.select(0.02):
            if key.data == "terminal":
                try:
                    data = os.read(master, 65536)
                    last_output = (last_output + data)[-16384:]
                except OSError:
                    pass
            else:
                line = sys.stdin.readline()
                command = json.loads(line) if line else {"stop": True}
                if command.get("stop"):
                    if not stopping:
                        os.kill(process.pid, signal.SIGINT)
                        stopping = True
                        deadline = time.monotonic() + 3
                else:
                    os.write(master, command["key"].encode("latin1"))
        if deadline and time.monotonic() > deadline:
            process.kill()
            break
    process.wait(timeout=3)
finally:
    if process.poll() is None:
        process.kill()
        process.wait(timeout=3)
    os.close(master)
if process.returncode:
    sys.stderr.buffer.write(last_output)
sys.exit(process.returncode)
