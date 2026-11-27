#!/usr/bin/env bash
# Cold PG16 replay against the established rev97 snapshot and fixed-clock probe.
set -euo pipefail
fixture=${CTP_AI97_FIXTURE:?set to established-ai evidence directory}
mode=${2:-prefix}; [[ $mode = prefix || $mode = cold ]]
suffix=${3:-accept}; [[ $suffix = accept || $suffix = reject ]]
out=${1:?output directory}; mkdir -p "$out"; out=$(realpath "$out")
plan=internal/gameplay/engine/native_source_plan.go
sed -e '/} else if purpose == nativeParticipantExecute && prefix.resume(ctx, state, command, runtime) {/a\
        fmt.Printf("prefix-hit %d matching=%t\\n", state.Revision, prefix.positiveMatchingPolicy)' -e '/^		current := state.NativeSourceTurn.Events.Current$/a\        fmt.Printf("prefix-count %d %d %s\\n",state.Revision,purpose,current.Callback)' "$plan" >"$out/plan.go"
jq -n --arg src "$PWD/main.go" --arg probe "$(realpath "$fixture/probe.go")" --arg plan "$PWD/$plan" --arg traced "$out/plan.go" '{Replace:{($src):$probe,($plan):$traced}}' >"$out/overlay.json"
if [[ $mode = cold ]]; then
 # Disable recording, not just the hit, for the old-path control.
 sed -i 's/if prefix != nil \&\& ctx == context.Background()/if false \&\& prefix != nil \&\& ctx == context.Background()/' "$out/plan.go"
fi
if [[ $suffix = reject ]]; then
 # Only the third *execution* factory rejects; the read planner succeeds.
 factory=internal/gameplay/service/native_participant_progress.go
 sed '/return func(actual engine.State, request engine.NativeParticipantProgressRequest).*{/a\        if actual.Revision == 99 \&\& !request.IsNativeSourceReadPlan() { actual.NativeSourceTurn.Events.Current.CallbackOrdinal++; fmt.Println("rejected locked suffix"); return nil, fmt.Errorf("late locked suffix rejected") }' "$factory" >"$out/factory.go"
 jq --arg f "$PWD/$factory" --arg replacement "$out/factory.go" '.Replace[$f]=$replacement' "$out/overlay.json" >"$out/reject-overlay.json"
 mv "$out/reject-overlay.json" "$out/overlay.json"
fi
GOMAXPROCS=2 go build -overlay "$out/overlay.json" -o "$out/probe" .
id=$(docker run -d --rm --tmpfs /var/lib/postgresql/data:rw -e POSTGRES_DB=probe -e POSTGRES_HOST_AUTH_METHOD=trust -p 127.0.0.1::5432 postgres:16-alpine); trap 'docker stop "$id" >/dev/null' EXIT
for i in {1..120}; do docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break; sleep .25; done
sql=(docker exec -i "$id" psql -AtX -U postgres -d probe -v ON_ERROR_STOP=1)
"${sql[@]}" -c 'CREATE ROLE anon;CREATE ROLE authenticated;CREATE ROLE service_role;'
docker exec -i "$id" pg_restore --exit-on-error --no-owner --no-privileges -U postgres -d probe <"$fixture/world.dump"
for m in supabase/migrations/2026081116[1-5]*.sql; do "${sql[@]}" <"$m" >/dev/null; done
port=$(docker port "$id" 5432/tcp); YEAR3_PROFILE= GOMAXPROCS=2 GOMEMLIMIT=2500MiB OPEN_CTP_RETAIL_GAMEDATA="$CTPCLIENT/ctp2/ctp2_data/default/gamedata" OPEN_CTP_RULES_MODE=retail OPEN_CTP_NATIVE_PROFILE=source-v1 PROBE_PORT=${port##*:} CPU_PROFILE="$out/cpu.pprof" "$out/probe" 2>&1 | tee "$out/log"
if [[ $suffix = accept ]]; then
 grep -q 'after rev=101 hash=41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7' "$out/log"
 [[ $(sed -n 's/.*body=//p' "$out/log" | paste -sd,) = set-social-policy,set-social-policy,move-unit,pass ]]
else
 grep -q '^rejected locked suffix$' "$out/log"
 grep -q 'after rev=98 hash=' "$out/log"
 [[ $(sed -n 's/.*body=//p' "$out/log" | paste -sd,) = set-social-policy ]]
fi
for spec in 'gameplay_command_receipts resulting_revision' 'gameplay_events sequence' 'gameplay_event_outbox sequence' 'gameplay_ai_exploration_history sequence'; do
 read -r table ord <<<"$spec"; "${sql[@]}" -c "select md5(row_to_json(r)::text) from public.$table r where game_id=771 order by $ord,1" >"$out/$table.rows"
done
# A rejected actor batch falls back to ordinary submissions after rollback.
# Count only the batch being tested, not those later recovery submissions.
sed '/^rejected locked suffix$/q' "$out/log" > "$out/dispatcher.log"
grep -q '^prefix-count 99 1 begin-all-cities$' "$out/dispatcher.log"
for step in '97 player-begin' '99 begin-all-cities' '99 begin-government' '99 finish-begin' '99 ai-finish-begin-turn' '99 consider-nuclear-war'; do
 read -r rev handler <<<"$step"; grep -q "^prefix-count $rev 1 $handler$" "$out/dispatcher.log"
 if grep -q "^prefix-count $rev 0 $handler$" "$out/dispatcher.log"; then [[ $mode = cold ]]; else [[ $mode = prefix ]]; fi
done
# The rejecting arm must also demonstrate a hit on the rejected command.
steps=('97 country-government'); if [[ $suffix = accept ]]; then steps+=('100 player-end'); fi
for step in "${steps[@]}"; do
 read -r rev handler <<<"$step"; grep -q "^prefix-count $rev 0 $handler$" "$out/dispatcher.log"
done

if [[ $mode = prefix ]]; then
 [[ $(grep '^prefix-hit ' "$out/dispatcher.log") = $'prefix-hit 97 matching=false\nprefix-hit 99 matching=true' ]]
fi
if [[ $suffix = accept ]]; then
 expected=57; [[ $mode = cold ]] || expected=29
 [[ $(grep -c '^prefix-count [0-9]* 0 ' "$out/dispatcher.log") = "$expected" ]]
fi
