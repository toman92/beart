#!/usr/bin/env python3
"""Time beart-tui from process launch to the first rendered frame.

The TUI requires a real terminal, so each run is started in a pseudo-terminal.
The first frame is detected when the rendered UI text appears on the PTY
(sidebar title "Nav" plus the detail pane title "Detail").
"""

from __future__ import annotations

import argparse
import errno
import fcntl
import os
import pty
import select
import signal
import statistics
import struct
import sys
import termios
import time


FRAME_MARKERS = (b"Nav", b"Detail")


def read_available(fd: int, timeout: float) -> bytes:
    ready, _, _ = select.select([fd], [], [], timeout)
    if not ready:
        return b""
    try:
        return os.read(fd, 65536)
    except OSError as exc:
        if exc.errno in (errno.EIO, errno.EBADF):
            return b""
        raise


def wait_for_frame(fd: int, timeout: float) -> tuple[float, bytes]:
    deadline = time.monotonic() + timeout
    buf = b""
    while time.monotonic() < deadline:
        remaining = max(0.0, deadline - time.monotonic())
        chunk = read_available(fd, min(0.05, remaining))
        if chunk:
            buf += chunk
            if all(marker in buf for marker in FRAME_MARKERS):
                return 0.0, buf
        else:
            # Child may have already written the frame before we polled.
            if all(marker in buf for marker in FRAME_MARKERS):
                return 0.0, buf
    raise TimeoutError(
        f"first rendered frame not seen within {timeout:.1f}s; "
        f"captured {len(buf)} bytes"
    )


def run_once(binary: str, env: dict[str, str], timeout: float) -> float:
    start = time.monotonic()
    cols = int(env.get("COLUMNS", "120"))
    rows = int(env.get("LINES", "40"))
    winsize = struct.pack("HHHH", rows, cols, 0, 0)

    pid, fd = pty.fork()
    if pid == 0:
        os.environ.clear()
        os.environ.update(env)
        # Set the slave size before exec so the TUI never reads a default.
        fcntl.ioctl(0, termios.TIOCSWINSZ, winsize)
        os.execv(binary, [binary])
        os._exit(127)

    fcntl.ioctl(fd, termios.TIOCSWINSZ, winsize)

    elapsed = None
    captured = b""
    try:
        _, captured = wait_for_frame(fd, timeout)
        elapsed = time.monotonic() - start
        try:
            os.write(fd, b"q")
        except OSError:
            pass
        # Give the TUI a moment to leave the alternate screen and exit.
        end_wait = time.monotonic() + 2.0
        while time.monotonic() < end_wait:
            chunk = read_available(fd, 0.05)
            if not chunk:
                waited_pid, status = os.waitpid(pid, os.WNOHANG)
                if waited_pid == pid:
                    pid = 0
                    break
        return elapsed
    finally:
        if pid:
            try:
                os.kill(pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            try:
                os.waitpid(pid, 0)
            except ChildProcessError:
                pass
        try:
            os.close(fd)
        except OSError:
            pass
        if elapsed is None and captured:
            sys.stderr.write(captured[-400:].decode("utf-8", "replace") + "\n")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True)
    parser.add_argument("--runs", type=int, default=5)
    parser.add_argument("--timeout", type=float, default=5.0)
    parser.add_argument("--budget-ms", type=float, default=150.0)
    args = parser.parse_args()

    required = ("HOME", "BEART_SOCKET_PATH", "BEART_TOKEN")
    missing = [name for name in required if not os.environ.get(name)]
    if missing:
        print(f"missing required environment: {', '.join(missing)}", file=sys.stderr)
        return 1

    env = os.environ.copy()
    env.setdefault("TERM", "xterm-256color")
    env.setdefault("COLUMNS", "120")
    env.setdefault("LINES", "40")
    env.pop("BEART_REMOTE", None)
    env.pop("BEART_AGENT_TOKEN", None)
    env.pop("BEART_TUI_LOG", None)

    samples_ms: list[float] = []
    for i in range(1, args.runs + 1):
        elapsed = run_once(args.binary, env, args.timeout)
        ms = elapsed * 1000.0
        samples_ms.append(ms)
        print(f"run {i}/{args.runs}: {ms:.1f} ms")

    median_ms = statistics.median(samples_ms)
    print(f"TUI cold start median: {median_ms:.1f} ms")
    print(f"TUI cold start budget: {args.budget_ms:.1f} ms")
    print("samples_ms=" + ",".join(f"{v:.1f}" for v in samples_ms))

    summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary_path:
        with open(summary_path, "a", encoding="utf-8") as fh:
            fh.write("### TUI cold start\n\n")
            fh.write(f"- Median: **{median_ms:.1f}** ms\n")
            fh.write(f"- Budget: {args.budget_ms:.1f} ms\n")
            fh.write(
                "- Samples: "
                + ", ".join(f"{v:.1f} ms" for v in samples_ms)
                + "\n"
            )
            if median_ms > args.budget_ms:
                fh.write("- Result: over budget\n\n")
            else:
                fh.write("- Result: within budget\n\n")

    if median_ms > args.budget_ms:
        print(
            f"WARNING: TUI cold start median {median_ms:.1f} ms "
            f"exceeds {args.budget_ms:.1f} ms"
        )
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
