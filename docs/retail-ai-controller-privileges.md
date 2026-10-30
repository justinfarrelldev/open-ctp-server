# Explicit controller-neutral difficulty policy

This is an opt-in shared-authority dependency, **not activation of the retail AI**. The live heuristic and existing captures remain unchanged. Independent original-binary/vendor verification remains deferred/unverified.

## Source and deliberate exclusions

`gs/gameobj/Player.cpp:421,461–466,502+` gives neutral slot0 the whole explored map, chooses controller-specific gold/materials and starting-advance caps/chances. `gs/utility/gameinit.cpp:400–439` chooses robot starter count but applies the location-score compensation independently. `gs/gameobj/Advances.cpp:800–822`, `bldque.cpp:973,1011`, `Player.cpp:2017`, and `gs/database/DiffDB.cpp:796–918` apply controller-specific science/production/income adjustments using global map-analysis handicap ranks. These are intentional source handicaps, **not misclassified memory/crash defects**. They are excluded by the requested no-AI-privileges contract (AI-059).

`DifficultyEffects.ControllerPolicy = "ctp2-controller-neutral-v1"` explicitly selects:

- Exact ordinary production prices and net income: no controller-specific multiplication, hidden-rank lookup or floating conversion, including values above2^53.
- Science cost remains ordinary base + difficulty science-handicap * owned discoveries, for both controllers. Neither human-only discount nor robot-only rank multiplier applies.
- Ordinary explicit starting gold and zero starting public works for human/AI nations. The neutral template uses the same captured difficulty starting-gold baseline and zero PW, not robot grants.
- Human baseline initial-advance caps/chances for every controller, retaining source ordered guaranteed/chance/cap chronology and actual mechanics RNG draws.
- Same location-score starter compensation for all controllers independently of human count; explicit nondefault network settler counts still win. It is not a hidden live gameplay query.
- No unexplored-map knowledge grant to the neutral actor. Ordinary maintained sight/observations remain authoritative.

Raw source coefficients are retained, not erased from pins. No import/default/game currently acquires this policy automatically. Empty policy retains both pre-existing server and source-DiffDB versions. Unsupported versions reject. New neutral pins reject research-cost ranges capable of overflowing valid ownership sets; this is Go-port hardening, not an invented original defect.

## TDD and review

- Missing field compile RED: `/tmp/ctp-retail-controller-difficulty-red.log`.
- Actual human97 versus expected161 RED: `/tmp/ctp-retail-controller-difficulty-runtime-red.log`.
- Unsupported-policy admission RED: `/tmp/ctp-retail-controller-admission-red.log`.
- Multiplier1 still loses an exact integer above2^53 RED: `/tmp/ctp-retail-controller-large-red.log`; fixed with early exact integer returns.
- Actual neutral8000 gold/500PW versus shared baseline RED: `/tmp/ctp-retail-controller-startup-red.log`.
- Actual AI `[a,late,tool]` versus shared `[b,late,tool]` RED: `/tmp/ctp-retail-controller-advance-red.log`; both source chance streams now draw once.
- Representable overflowing handicap admission RED: `/tmp/ctp-retail-controller-overflow-red.log`. An initial MaxInt JSON case already rejected as malformed (not a runtime arithmetic RED); a subsequent too-small bound fixture was corrected before recording the real representable overflow case. Startup test initially had a fixture-only pointer/value compile error, not an implementation failure.
- GREEN/refactor: dedicated controller tests and existing difficulty/starting-advance/startup/neutral tests pass. Refactoring hoists invariant difficulty-policy lookup outside the actor loop and keeps all legacy branches untouched.
- Source review distinguishes intentional handicap exclusion from unsafe source bugs, verifies first-age chance order, shared location compensation and no RNG draw in price/income queries. No imported catalog ownership changes or AI-only resource authority.

Full selected-installation/actual PostgreSQL repository and affected race/vet gates are run during the atomic increment, plus the unchanged `swag init` pre-commit hook. Exact freeze remains301 entries (no new production file). See lane checklist for final status. Whole-controller activation must explicitly require/select this version; that remains pending with the full replacement.
