# Actual owner fiscal rates and source PW-before-science proposals

## Source policy and arithmetic

`CtpAi::BeginTurn` (ctpai.cpp:1415–1439) reads the PREVIOUS active strategy's PublicWorksPercent/SciencePercent, applies public works FIRST, then science, then research, BEFORE map analysis/diplomacy/new strategy selection. `OriginalFiscalPolicy` binds those exact present signed32 fields/zero overlays to immutable effective-strategy provenance. Missing fields are not zero: the source ignores failed getters and can consume indeterminate locals; this extends AI-012's missing configuration exclusion. Out-of-range percentages reject rather than relying on source assertions.

`Player::SetTaxes` (Player.cpp:3853+) caps science by current government MaxScienceRate. `SetMaterialsTax` (3882+) converts fraction -> percent using `sint32(m*100)`, then back to fraction. A policy58/100 binary64 fraction multiplies to57.999... and truncates to57. AI-057 excludes that unintended percent loss: ordinary shared integer rates preserve58 exactly. No AI-only budget/resource change is introduced; the existing ordinary integer setter already has this safe behavior for all controllers.

## Explicit source cap and actual mechanics quote

Optional `RuntimeGovernmentFiscal` retains raw source MaxScienceRate and closed versioned metadata. Retail projection creates it ONLY when the actual raw field exists, parses and agrees with its typed source value; missing raw source is UNKNOWN, not fiscal0. Old pins omit/unmigrated. Legacy rounded MaxSciencePercent does not certify native33.3 as33.

`ExactSciencePercent` checks fraction round-trip: nearest candidate percent/100 must equal the source fraction. Checking `fraction*100 == integer` itself is unsafe because the binary multiplication can round DOWN for integer29/57/58; an all101-percent regression demonstrates the correct certificate. Truly fractional percentages (e.g.33.3) remain unavailable for this integer native bridge, not silently rounded.

`Inspector.OwnFiscalRates` emits an independently owned current actor/revision/turn quote only for an explicit native fiscal government. Current science/PW pointers preserve missing vs known0. A native exact source cap is known ONLY when it equals the cap obtained from the SAME actual ordinary science-clamp helper/current nation effects. Missing effects/current fields, unknown government and fractional or mismatched source/ordinary limits never become defaults.

The viewer publishes only its own quote. Native fiscal metadata enables bounded ordinary integer0..100 science/PW advertisements, including explicit0; legacy pins retain their previous option set. These are all existing ordinary command values, not extra authority. Unknown current values are not incorrectly omitted as a guessed current0/100. No whole-map forecast or foreign economy scan is added.

## Source snapshot bridge and actual acceptance

`PlanOwnedFiscalRates` requires the actual bound quote and exact ordinary actor/field/value action. It proposes PW first. Only after fresh accepted PW matches the source desired value does it consider science; an independently known earlier PW change does not require a later unknown science cap. Desired science is compared with the actual accepted CLAMPED result, so a request100 storing50 does not repeat forever. Missing source/current/advertisement knowledge stays unknown. Positive zero fields require an actually present, nonnull named payload value—absence is not0.

Actual source program PW58/science100 + actual ordinary government switch/cap50 + current0/0 gives PW58 command -> accepted58 -> science100 command -> accepted50 -> canonical restart -> known done/no repeated capped command. An explicit ZERO strategy overlay proposes PW0 rather than losing it to a truthiness/default path. No RNG draws are added. Stale/foreign quotes/policy, missing current/cap/advertisement, unknown raw fractions, missing-key0 payload substitution and source missing/invalid percent guards are tested. Current quote pointers and foreign tax changes cannot affect own facts.

Go-only source arithmetic fixture proves58/100*100 truncates to57; actual shared body preserves58. The initial native-cap certificate rejected exact percentages on lossy multiplication, and the initial payload-map read could treat a missing named zero field as0. Both GO-port bugs have runtime RED regressions and are not attributed to original CTP2. Source raw-rate omission also has a runtime RED, preventing inferred native0.

Logs `/tmp/ctp-retail-ai-fiscal-{profile-red,profile-green,quote-red,quote-green,policy-red,policy-green,percent-red,zero-field-red,missing-rate-red,review,all-tests,race,vet,commit}.log`.

## Remaining full-governor scope

This is an actual observer-backed, ordinary-command proposal bridge and independent rate acceptance—not the persistent early-turn phase graph or complete governor. Retained previous/new strategy boundaries, government anarchy/RNG lifecycle and source tax/script trigger callback chronology, new-game source activation, fractional-percent ordinary mechanics, fresh economic/slider/city forecasts and whole-controller orchestration remain unfinished. Other controller phases cannot silently reuse this policy at the wrong boundary. Independent original-binary verification remains deferred.
