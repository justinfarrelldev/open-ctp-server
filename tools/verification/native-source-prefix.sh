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
# Contiguous economy successors enter inside the callback run, not through
# the outer dispatch switch. Count those successful FIFO entries separately.
economy=internal/gameplay/engine/native_source_economy_writer.go
sed '/^\s*kind = s.state.NativeSourceTurn.Events.Current.Callback$/a\
        println("economy-entry", s.state.Revision, int(s.purpose), string(kind))' "$economy" >"$out/economy.go"
jq --arg k "$PWD/$economy" --arg v "$out/economy.go" '.Replace[$k]=$v' "$out/overlay.json" >"$out/economy-overlay.json"; mv "$out/economy-overlay.json" "$out/overlay.json"
if [[ $mode = cold ]]; then
 # Disable the owned decide/submit path, not just its final resume.
 batch=internal/gameplay/service/ai_command_batch.go
 sed 's/if canDecideNative(ctx, local.sources) {/if false {/' "$batch" >"$out/batch.go"
 jq --arg k "$PWD/$batch" --arg v "$out/batch.go" '.Replace[$k]=$v' "$out/overlay.json" >"$out/cold-overlay.json"
 mv "$out/cold-overlay.json" "$out/overlay.json"
fi
if [[ $suffix = reject ]]; then
 # Reject the third ordinary execution admission after actual body/old work
 # checks, regardless of how its proposal was obtained. The nested mutation
 # must die with the rejected actor transaction.
 factory=internal/gameplay/engine/native_participant_callback_admission.go
 sed '/return validateAIWorkTransition(state, request.Command)/i\
        if request.Revision == 99 { state.NativeSourceTurn.Events.Current.CallbackOrdinal++; fmt.Println("rejected locked suffix"); return fmt.Errorf("late locked suffix rejected") }' "$factory" >"$out/factory.go"
 jq --arg f "$PWD/$factory" --arg replacement "$out/factory.go" '.Replace[$f]=$replacement' "$out/overlay.json" >"$out/reject-overlay.json"
 mv "$out/reject-overlay.json" "$out/overlay.json"
fi
guard=internal/gameplay/engine/native_source_command_prefix.go
sed -e '/^func (p \*NativeCommandPrefix) captureInput.*{/a\
        println("world-input-guard")' -e '/^func exactPrefixCopy.*{/a\
        println("world-output-guard")' "$guard" >"$out/guard.go"
jq --arg k "$PWD/$guard" --arg v "$out/guard.go" '.Replace[$k]=$v' "$out/overlay.json" >"$out/guard-overlay.json"
mv "$out/guard-overlay.json" "$out/overlay.json"
factory=internal/gameplay/service/native_participant_progress.go
sed '/return func(actual engine.State, request engine.NativeParticipantProgressRequest).*{/a\
        fmt.Printf("policy-call %d read=%t\\n", actual.Revision, request.IsNativeSourceReadPlan())' "$factory" >"$out/policy.go"
jq --arg f "$PWD/$factory" --arg v "$out/policy.go" '.Replace[$f]=$v' "$out/overlay.json" >"$out/policy-overlay.json"; mv "$out/policy-overlay.json" "$out/overlay.json"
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
 grep -q 'after rev=98 hash=bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949' "$out/log"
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
steps=('97 begin-sliders'); if [[ $suffix = accept ]]; then steps+=('100 player-end'); fi
for step in "${steps[@]}"; do
 read -r rev handler <<<"$step"; grep -q "^prefix-count $rev 0 $handler$" "$out/dispatcher.log"
done

if [[ $mode = prefix ]]; then
 hits=$'prefix-hit 97 matching=false\nprefix-hit 98 matching=false\nprefix-hit 99 matching=true'; [[ $suffix != accept ]] || hits+=$'\nprefix-hit 100 matching=false'
 [[ $(grep '^prefix-hit ' "$out/dispatcher.log") = "$hits" ]]
fi
if [[ $suffix = accept ]]; then
 expected=12
 if [[ $mode = cold ]]; then
  expected=55
  [[ $(grep '^economy-entry [0-9]* 0 ' "$out/dispatcher.log") = $'economy-entry 99 0 city-pre-production\neconomy-entry 99 0 begin-production' ]]
 fi
 [[ $(grep -c '^prefix-count [0-9]* 0 ' "$out/dispatcher.log") = "$expected" ]]
fi

if grep -q "^world-.*-guard$" "$out/dispatcher.log"; then echo "unexpected world guard" >&2; exit 1; fi

if [[ $mode = prefix ]] && grep -q "^policy-call .* read=false$" "$out/dispatcher.log"; then echo "repeated locked chooser" >&2; exit 1; fi
