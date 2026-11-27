#!/usr/bin/env bash
# The locked planner runs once. Only a missing companion should make the
# controller reader run the dispatcher a second time. No production counter.
set -euo pipefail
file=internal/gameplay/engine/native_source_plan.go
line=$(grep -n '^func prepareNativeParticipantSource(' "$file" | cut -d: -f1)
profile=$(mktemp); trap 'rm -f "$profile"' EXIT
for mode in hit miss; do
  want=1; if [[ $mode == miss ]]; then want=2; fi
  go test ./internal/gameplay/service -run "^TestBatchQuiescentInputTransfersOnlyToObservation$/^${mode}$" -count=1 \
    -coverpkg=./internal/gameplay/engine -covermode=count -coverprofile="$profile"
  awk -v block="$file:$line." -v want="$want" 'index($1,block) && $3 == want { found++ } END { if (found != 1) { print "expected", want, "dispatcher preparations"; exit 1 } }' "$profile"
done
