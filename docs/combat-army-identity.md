# Combat army identity after casualty removal

## Defect and correction

`applyCombat` retained pointers into the canonical `Armies` slice across casualty
removal. Removing the first army compacts that slice. The borrowed defender
pointer can then refer to the attacker (or the attacker pointer to the defender).
The old outcome lookup therefore reports `retreated` even after destroying the
opposing force. It also loses the real winner's capture/movement/veteran effects.

Retain scalar army identities and owned member-ID snapshots before removal.
Re-read each unit by ID while removing casualties/single-use units. Determine
surviving armies and perform victory effects using those stable identities,
re-reading the actual surviving attacker for capture eligibility. Do not use a
borrowed pre-removal army as a post-removal identity or membership authority.

This is a **Go slice/pointer lifetime defect**, not a newly counted original CTP2
bug. Source cross-check: `ArmyData.cpp::Fight`6510+ retains attacker/defender
owners and submits explicit Army/Unit handles to BattleAftermath;
`armyevent.cpp::AftermathEvent`913+ re-reads the actual defending cell and checks
the attacking Army handle's validity/surviving HP before applying aftermath.
This patch fixes the current compatibility resolver's identity bug; it does not
claim to implement the complete native BattleAftermath/SLIC/slavery chronology
or adopt all original aftermath predicates without their separate safety audit.

Both attacker-victory and defender-victory regressions fail at runtime against
the original published combat body: each reports false `retreated`. They pass
with the narrow identity patch, checking actual capture/owner/position/veteran
semantics, rather than merely comparing a regenerated hash with itself.

## Exact artifact consequence: retired faulty oracle

The classic compatibility repair first restored the historical fullgame pin
without changing any expected artifacts. After that repair, the complete public
command trace with the lifetime correction is **identical** to the historical
trace. All 244 event identities/sequences/commands match. Exactly one event
payload changes: sequence195 `combat.resolved` now correctly reports
`attacker_won` instead of `retreated`, with the same attacker0/defender1 losses.

Terminal rules, turn51, revision244, winner, city owner/population and RNG remain
unchanged. Terminal unit/fog roots change because the genuine winning survivor
moves into the defeated cell and receives the existing legacy veteran reward.
Keeping the old golden would require deliberately restoring the false outcome;
that faulty oracle is excluded, not made into a supported new combat rule.

Accordingly, only row one's exact reviewed artifact pair is renewed:

| Artifact | Retired false-retreat oracle | Corrected identity |
|---|---|---|
| State | `84da04f44b72b45f00f7b16aa819ad0c99c652487350c0f2b9853cf53095ed51` | `fee1182882411e3066720b31d344f839291ef618e1a24790447034129ade2f03` |
| Events | `465beb745a570fd80f321b13895593245664399f219f1e599bf354899746c1be` | `1f8b4993ea677fe1bc73866c844fe048bb52c289d2e6b07139bffedbe7014b06` |

This is an explicit, source/semantic-regression-backed exception to preserving
historical artifact literals, **not** a budget, command-permission, terminal,
fixture-seed or restart/equality relaxation. The strict expected hashes remain
mandatory. Other rows' expected artifacts are unchanged.

Evidence: `.git/verification/combat-army-identity/` and the historical/public
trace data in `.git/verification/failing-acceptance-priority/`.
The narrow candidate excludes unrelated native/cell WIP. Complete engine, AI,
rules, visibility, service, HTTP and fullgame normal suites pass; file-reading
AST inventory tests are separately run unchanged against exact candidate source
files because Go overlays do not virtualize os.ReadFile. Exact569 freeze and
all standard vet analyzers pass. Combat/capture/victory/death races pass;
complete visibility/service/HTTP runtime races pass. The three exact fullgame
acceptance races pass individually in64.993s/64.815s/71.140s after the final
legacy-order-preserving refactor, with unchanged scenario budgets and timeout
bounds. The complete mixed-worktree fullgame suite also passes (56.122s),
including clean/clean/restart equality and unchanged row-two acceptance.

Full AI/native lifecycle and the failing nuclear/map authority acceptance remain
separate gates. These results do not certify unrelated staged/unpublished work.
