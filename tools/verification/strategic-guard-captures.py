#!/usr/bin/env python3
"""Replay only the captured standalone selector, counting actual guard entries."""
import argparse
import json
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--late-fallback", action="store_true",
                    help="negative control: decline after the codec savepoint")
args = parser.parse_args()
tools = Path(__file__).resolve().parent
root = tools.parents[1]
engine = root / "internal/gameplay/engine"
with TemporaryDirectory() as tmp:
    out = Path(tmp)
    overlay = {}

    def instrument(file, old, new):
        path = engine / file
        src = path.read_text()
        if src.count(old) != 1:
            raise SystemExit(f"instrumentation seam changed: {path}: {old}")
        dest = out / file
        dest.write_text(src.replace(old, new))
        overlay[str(path)] = str(dest)

    entry = "func captureGuardedWorld(state State, r *rules.RuntimeRules) (guardedWorld, error) {"
    instrument("native_snapshot_tiles.go", entry, entry + '\n\tprintln("GUARD capture")')
    call = "err = tc.run(&s, callbackNeedsAdmission)"
    instrument("local_event_guard_test.go", call,
               'println("GUARD locked", locked)\n\t' + call + '\n\tprintln("GUARD done")')
    if args.late_fallback:
        # The writer has already populated slotImages and all late checks passed.
        success = "return &nativeSourceResolutionSession{state: &next,"
        instrument("local_event_guard.go", success, "if s.processing { return nil }\n\t" + success)
    manifest = out / "overlay.json"
    manifest.write_text(json.dumps({"Replace": overlay}))
    test = "^TestCapturedLocalEventGuard$/^runStrategicSelectionEvent$/^accepted$"
    cmd = ["go", "test", "-count=1", "-v", "-overlay", str(manifest),
           "-run", test, "./internal/gameplay/engine"]
    run = subprocess.run(cmd, cwd=root, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    print(run.stdout, end="")
    if run.returncode:
        sys.exit(run.returncode)
    entries = [line for line in run.stdout.splitlines() if line.startswith("GUARD ")]
    expected = ["GUARD locked false", "GUARD capture", "GUARD done",
                "GUARD locked true", "GUARD done"]
    if entries != expected:
        sys.exit(f"expected one cold capture and zero locked captures; observed: {entries}")
    print("captureGuardedWorld entries: cold=1 locked=0")
