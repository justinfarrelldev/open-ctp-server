#!/usr/bin/env python3
"""Count candidate tile loads in a real Huge borrowed human Sort replay.

Set CTP_VALIDATION_CAPTURE to the established Huge rev97 (or rev76) state.
This is an operation count, not a benchmark of HTTP turn latency.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--disable-mask', action='store_true',
                    help='negative control: discard the visibility mask at the real caller')
args = parser.parse_args()
root = Path(__file__).resolve().parents[2]
engine = root / 'internal/gameplay/engine'
common = subprocess.check_output(['git', 'rev-parse', '--path-format=absolute', '--git-common-dir'],
                                 cwd=root, text=True).strip()
quota = Path(common) / 'verification/go-quota/bin'
if (quota / 'go').is_file():
    os.environ['PATH'] = str(quota) + os.pathsep + os.environ['PATH']
if not os.environ.get('CTP_VALIDATION_CAPTURE'):
    raise SystemExit('CTP_VALIDATION_CAPTURE is required')

with tempfile.TemporaryDirectory() as tmp:
    out = Path(tmp)
    overlay = {}

    def instrument(name, changes):
        src = engine / name
        text = src.read_text()
        for old, new in changes:
            if text.count(old) != 1:
                raise SystemExit(f'{name}: candidate-loop observation point changed: {old}')
            text = text.replace(old, new)
        dest = out / name
        dest.write_text(text)
        overlay[str(src)] = str(dest)

    instrument('native_source_exploration_bid.go', [
        ('for i := 0; i < count; i++ {', '''loads := 0
        if !indexed { defer func(){ println("CANDIDATE_LOADS", count, loads) }() }
        for i := 0; i < count; i++ {'''),
        ('candidate := state.Tiles[n]', 'loads++; candidate := state.Tiles[n]'),
    ])
    if args.disable_mask:
        instrument('human_sort_provenance.go', [('true, routing.exploreCells())', 'true, nil)')])
    manifest = out / 'overlay.json'
    manifest.write_text(json.dumps({'Replace': overlay}))
    result = subprocess.run(['go', 'test', '-overlay', str(manifest), '-run', '^$', '-count=1',
                             '-bench', '^BenchmarkCapturedHumanSortGeometryRead$/^replay$',
                             '-benchtime=1x', './internal/gameplay/engine'], cwd=root, text=True,
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    if result.returncode:
        raise SystemExit(result.stdout)
    counts = re.findall(r'CANDIDATE_LOADS (\d+) (\d+)', result.stdout)
    if not counts or set(counts) != {('9800', '13')}:
        raise SystemExit(f'expected 13 of 9800 candidate loads per borrowed scan; observed {set(counts)}')
    print(f'{len(counts)} borrowed historical scans: 13 of 9800 candidate tiles loaded in each')
