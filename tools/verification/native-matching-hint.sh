#!/usr/bin/env bash
# Only the second accepting rev99 execution has a hint. Count its return into
# the locked chooser, not elapsed time or a chooser call also made on a miss.
set -euo pipefail
: "${CTP_NATIVE_BATCH_CAPTURE:?set to established-ai/state97.json}"
plan=internal/gameplay/engine/native_source_plan.go
line=$(grep -nF 'if prefix.positiveMatchingPolicy {' "$plan" | cut -d: -f1)
profile=$(mktemp); trap 'rm -f "$profile"' EXIT
go test ./internal/gameplay/service -run '^TestCapturedCommandPrefixMatchingChooser$/^accept$' -count=1 \
  -coverpkg=./internal/gameplay/engine -covermode=count -coverprofile="$profile"
awk -v block="$plan:$line." 'index($1, block) && $3 == 1 { hit++ } END { if (hit != 1) { print "expected one positive matching resume"; exit 1 } }' "$profile"
