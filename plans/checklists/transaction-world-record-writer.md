# Transaction-owned world record writer

- [x] Inventory actor savepoints: support (Nations), unit begin (Units), director and legacy agreements (read), closed government/revolt (Nations), improvements (Overlays/Nations), governor (Cities/Nations), matching prefix (Diplomacy/Nations), match cycles (Armies/Cities/Nations), move-prefix (Armies), entrench (Armies/Units).
- [x] Read measured PG97 closed-governor/planning-transfer CPU profiles under common git verification/huge-seven; JSON codec and world copies remain substantial.
- [x] RED: common record-set savepoints, nested aliases, spare capacity and branch rollback tests (compile failure captured).
- [x] GREEN: common transaction writer for collections and explicit producer write sets; retain guarded cold ingress.
- [x] Refactor governor onto common ownership protocol.
- [x] Extend formerly whole-world construction staging/completion (matched founding, clear, CreatedArmy, initial interface, ZeroProduction); physical constructors remain cold.
- [x] Validate captured/full actor and rounds, hashes/refusal/SQL parity and fork reduction against integrated baseline.
- [x] Review ownership, malformed selectors, error fallback and original CTP2 construction staging (armyevent.cpp SettleOrder/ClearOrders and interfaceevent.cpp OpenInitialCityInterface). Added RED/GREEN regressions for noncanonical unit selectors and unadmitted foreign city subjects.
- [x] Atomic implementation commit (normal pre-commit hook; no hook changes).

## Evidence

Common git directory: `verification/huge-seven/transaction-record-writer`.
Baseline integrated build: `0547e500`. `prepare.py` builds verification-only overlays; `compare.py` checks ordered traces and SQL fingerprints. Copy accounting includes journal seeding: counts complete collection codecs, individual record codecs, records and codec-input JSON bytes (not physical heap bytes). Cheap State rollback headers remain; no callback boundary is removed and no header-count reduction is claimed.

| Workload | Collection forks before → after | Records before → after | Codec-input bytes before → after |
| --- | --- | --- | --- |
| Three real rounds | 4464 → 3439 | 6805669 → 6596399 | 5073519009 → 4865847119 |
| Full PG97 actor, accepted | 164 → 125 | 207021 → 206889 | 159233748 → 156365555 |
| Full PG97 actor, late rejected suffix | 121 → 101 | 187074 → 186998 | 141191538 → 139619202 |

Whole tile-collection forks across rounds: 691 → 670. Ordered trace: 104 commands, 1598 callbacks, 107 state/result hashes, SHA256 `f676fe53370ec3658ac00d413a0f8cfdab6b32e3f4e0bfec33bbf6817954b1aa`, identical. All four SQL tables match (108 receipts, 109 events, 109 outbox rows, 15 exploration rows). PG97 accept reaches revision101/hash `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`; rejection retains revision98/hash `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`. Both original prefix/admission/refusal assertion scripts pass. The single revision97 publication interval is unchanged; reductions are measured over the complete actor, not falsely attributed to that one command.

Targeted final race/ownership tests, captured Governor/late move refusal, captured race and `go vet ./internal/gameplay/engine` pass. Fresh isolated PostgreSQL migration tests pass. `go test ./...` fails the already-stale freeze manifest and unavailable default retail/capture paths. Fixture engine run completed with only 13 missing released-gamedata-path failures; all 13 pass after supplying the ignored `ctp2` source symlink (`engine-released-rerun.log`). No freeze manifest or hook was changed.

Final review strengthened malformed-selector/foreign-subject ownership after the captured runs; canonical fixture selectors and copy counts are unchanged. Regression logs: `selector-{red,green}.log`, `city-selector-{red,green}.log`. Physical CreateCity/CreateUnit remain cold, including arbitrary constructor sources; scheduler admission, persistence and service observation are unchanged.
