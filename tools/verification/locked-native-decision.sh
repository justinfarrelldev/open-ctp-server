#!/usr/bin/env bash
# Verify independent fresh PG restores, including the late rejection and
# ordinary re-admission following actor rollback.
set -euo pipefail
out=${1:?fresh output directory}
[[ ! -e $out ]]; mkdir -p "$out"
for outcome in accept reject; do
 for mode in cold prefix; do
  bash tools/verification/native-source-prefix.sh "$out/$mode-$outcome" "$mode" "$outcome"
 done
 for f in "$out/cold-$outcome/"*.rows; do cmp "$f" "$out/prefix-$outcome/${f##*/}"; done
done
