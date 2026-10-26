# Retail setup settings

## Source review and contract
- [x] Inspect original CTP2 source before implementation (custommapscreen.cpp, wldgen.cpp, Diffcly.cpp, Advances.cpp call sites, barbarians.cpp, GoodyHuts.cpp, GameSettings.cpp).
- [x] Identify bundled post-release data modifications; distinguish executable semantics from data provenance.
- [ ] Pin validated setup options without changing existing world-shape behavior.
- [ ] Apply retail map dimensions and continuous map controls to generation.
- [x] Apply difficulty starting AI gold/public works, research handicap/human bonus, base happiness/riots, selected pollution model, and AI production/gold multipliers.
- [ ] Verify remaining difficulty effects and original strength-history timing; validate all imported effects and clone isolation.
- [ ] Apply barbarian risk to huts and spontaneous gameplay.
- [x] Apply retail Bloodlust victory-selection semantics; preserve score/diplomacy and reject conflicting Gaia selection.
- [x] Gate city emissions and global pollution history/disasters; retain original unconditional nuclear damage/history.
- [ ] Provide dedicated civilization leader naming if needed by server contract.

## Verification (red → green → refactor for each implementation slice)
- [ ] Add failing source-backed setup/parity tests before implementation.
- [ ] Pass focused tests and refactor each slice.
- [ ] Run regression suites, including startup and client-facing contracts.
- [ ] Re-read original source after implementation and review all changes for parity/safety.
- [ ] Publish client integration contract, defaults, mappings, and any remaining parity limitations.
- [ ] Make atomic commits using the unchanged pre-commit hook.
