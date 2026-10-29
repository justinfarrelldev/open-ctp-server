# Observer-only native goal capability bid pretests

`retail.AssessGoalBidPretest` ports `CTPGoal::Pretest_Bid`. This is a capability **bid**, not ordinary command permission or complete scheduler/controller integration. No canonical world/cargo/foreign unit query is available.

## Source chronology

- Fuel range check precedes CanBombard target compatibility. Limited fuel retains `CalcRemainingFuel`'s 1,000,000-point minimum initializer, k_MOVE_AIR_COST 100, positive integer truncation, sqrt-to-integer target distance and inclusive exact-fuel equality.
- With transports, loaded cargo returns CargoTestOrderHere immediately: only ILLEGAL and INVALID_TARGET fail. LACKS_GOLD, NEEDS_TARGET and NO_MOVEMENT do not make the bid impossible. An empty transport needed by the current transport deficit also returns true before normal land/order/entry checks.
- Normal land eligibility is `(Land OR Mountain) AND NOT Air`, required for Self-owner-mask City or GoodyHut. This is an independent predicate, unlike needed-force target branch precedence. Nuclear-capable armies retain source Diplomat direct-launch reservation: ordinary staging requires own empty noncity territory. Do not invert this guard.
- Normal TestOrder rejects only ILLEGAL, followed by CanEnter. Other order-test outcomes still permit bids; later ordinary authoritative commands enforce actual gold, movement, target and effects.

`OriginalGoalPolicy.BidPretestPolicy` derives the exact CanBombard class bit and independent City/Self-or-hut flags from the bound original policy, not guessed roles/domains or unrelated NoTransport/needed-force precedence.

## Safety and knowledge

AI-034 excludes ignored failed GetNearestRefuel/-1 distance discounts: known no destination rejects a fuel-limited bid; unavailable own refuel information remains unknown. Checked wide return-distance sums and transport deficit comparisons avoid source signed32 overflow. AI-018 safe owned graphs/facts replace GetCargo/HasCargo/GetCargoMovementType's null cargo-list dereferences.

Inputs are certified CURRENT own/public predicates; unsupported or estimated current legality stays nil, not an assertion of actual eligibility. Three-valued source branches preserve early cargo success: a late entry rejection cannot decide a bid when an unknown earlier cargo branch might pass. Independent pre-cargo fuel/bombard rejection can still decide false. Agreeing cargo/normal branches can decide without an irrelevant census. Partial metadata is admitted only when consistent: negative/overflow counts, impossible carrier/capacity/loaded graphs, unsupported order results and invalid distance/fuel ranges fail explicitly. No source outcome grants resources or bypasses ordinary authority.

## Evidence

Missing-API REDs `/tmp/ctp-retail-ai-goal-bid-pretest-red.log`, `...-goal-bid-policy-red.log`; an initial reused test-helper-name collision was a fixture compile error, not a runtime mechanics regression. GREEN/review `...-goal-bid-pretest-green.log`, `...-goal-bid-pretest-review.log`.

Literal source fixtures cover all six order-test outcomes for normal and loaded-cargo branches, early loaded/needed-empty transport success despite later land/nuclear/order/entry failure, deficit already filled, mixed Land/Air rejection, exact native nuclear staging, fuel599 versus600 with distance3+return3, sqrt(8) truncation, known absent refuel, unknown fuel and independent rejection. Additional source ceiling 2,000,000→1,000,000 and 10,000+MaxInt32 return-distance fixtures prevent unbounded fuel/overflow discounts. A genuine runtime RED `...-goal-bid-admission-red.log` fixed known zero transports with cargo when legacy capacity metadata was omitted. Unknown cargo branch agreement/disagreement, malformed inputs and nil/canceled context are reviewed.

Full own/public fuel/cargo/capability/refuel/target producers, ordinary native order/task bodies, cached matching facts, resource allocation/rally/lifecycle and activated multi-action controller/game/restart/huge-map acceptance remain unfinished. This source-backed component does not independently verify original-binary behavior.
