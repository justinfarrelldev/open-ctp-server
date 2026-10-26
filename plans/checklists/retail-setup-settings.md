# Retail setup settings

## Source review and contract
- [x] Inspect original CTP2 source before implementation (custommapscreen.cpp, wldgen.cpp, Diffcly.cpp, Advances.cpp call sites, barbarians.cpp, GoodyHuts.cpp, GameSettings.cpp).
- [x] Identify bundled post-release data modifications; distinguish executable semantics from data provenance.
- [x] Pin validated setup options without changing existing world-shape behavior; expose applied settings in viewer-safe rules projections.
- [x] Apply retail map dimensions and all six quantized map sliders through a versioned geometric/crater/plasma2 source port, histogram/coastal passes, and original goods spacing.
- [x] Apply difficulty starting AI gold/public works, research handicap/human bonus, base happiness/riots, selected pollution model, and AI production/gold multipliers.
- [x] Apply single-human original starting-unit/location-score compensation while retaining multiplayer and explicit custom settler counts.
- [x] Validate imported difficulty effects and deep-copy isolation; preserve original display metadata and document dormant source fields.
- [x] Apply all four ORIGINAL barbarian profiles (not modified shipped-installation probabilities), hut intervals/limits, turn bounds, unit ranking, spontaneous spawning and normal persisted hostile-barbarian AI authority.
- [x] Exclude the hostile barbarian faction from empire slots and victory, forbid pacification/empire-policy commands, and retain original pre-first-city support behavior.
- [x] Unify yearly effects across production sequential, long-turn, simultaneous and hybrid policies; add policy-boundary and public restart/barbarian-AI regression tests.
- [x] Apply retail Bloodlust victory-selection semantics; preserve score/diplomacy and reject conflicting Gaia selection.
- [x] Gate city emissions and global pollution history/disasters; retain original unconditional nuclear damage/history.
- [x] REQUIRED: dedicated per-participant civilization leader name, independent of account name and game title; persist during setup, pin into the started nation, expose through authorized game/player projections, validate input, and document client integration (`docs/civilization-leader-names.md`).

- [x] Correct RNG to original RandGen.cpp with a shared private persisted stream, source draw ordering (including Next(1)), Vandals-first initialization, original hut rolls and copied map-plugin stream; retain Go golden/restart/privacy tests and remove Python helpers.
- [x] Preserve original DiffDB ahead-branch direction/float temporaries for new imports while retaining older pinned adjustment behavior.

## Verification (red → green → refactor for each implementation slice)
- [x] Add failing source-backed setup/parity tests before each implementation slice.
- [x] Pass focused tests and refactor each slice; validate plasma2, geometric and crater outputs against independently compiled C++ source oracles.
- [x] Run `go test ./...`, `go vet ./...`, focused race suites (game/world/gameplay/onboarding), and isolated PostgreSQL fresh/legacy migration assertions; refresh the explicit production inventory/hashes without weakening negative-case checks.
- [x] Re-read original source after implementation and review parity/safety: RandGen, Player::InitPlayer/BeginTurn, Strengths, MapAnalysis handicap ratios, DiffDB adjustment methods, barbarians/GoodyHuts, map plugins/wldgen, pollution and Gaia settings. Corrected modulo-one draws, two-coordinate spawn draws, post-cutoff annual chance consumption, initial research order, strength asset categories and yearly snapshots. Compatibility boundaries remain explicit in the client contract.
- [x] Publish client integration contract, defaults, mappings, and compatibility boundaries (`docs/retail-game-setup.md`); update the starting-discovery contract.
- [x] Make atomic commits using the unchanged pre-commit hook (difficulty/leader/map slices, Python cleanup, original RNG core, integrated risk/economy parity and contracts).
