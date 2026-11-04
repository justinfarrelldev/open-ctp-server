# Owned execution and callback-free admission preparation

This workflow removes repeated derived work only at proven ownership boundaries.
It does not grant a queue/body/source/history permission or introduce broad COW.

## Validated typed Tile copies

The execution clone still validates State before copying and normalizing, preserves
transient NativeSourcePreflight denial, owns mutable data and retains JSON omission,
UTF8 replacement, nil/empty, RawMessage/time/custom-codec semantics. Only already
typed Tile's outer custom decoder is bypassed by a same-field defined alias; its
raw duplicate/null/aliased-key validation cannot apply to a typed struct. Nested
native codecs still execute. Ordinary raw decoding is unchanged, and new Tile
fields automatically participate. No blanket custom-codec bypass or shallow clone.
Actual256-Tile allocation RED21519→below2560 and full JSON oracle/native-pointer
ownership regression cover this boundary.

## Fresh decoder-owned admission

All ten original raw source JSON validators and ordinary Unmarshal/error handling
remain. The fresh typed state has no external callback or borrowed mutation before
canonicalClone, which validates BEFORE copying/normalizing. Remove only the prior
duplicate typed ValidateState. Actual decoder RED3209 vs3103 reference allocations;
combined optimized path/reference2935 each. This does NOT apply across callbacks:
Apply retains its second validation after the evidence verifier. An actual hostile
verifier mutates a borrowed phase root; admission rejects with no body/work/RNG/
event prefix. That already-green safety regression is not falsely called a RED.
New source-schema/validator aggregation work is deliberately excluded.

## Empty resolution baseline

When policy resolves zero stored commands, the owned execution state is still
validated before batch/year work. There is no order that can consult a replay
baseline, so no unused world copy is retained. Nonempty resolutions keep the exact
isolated clone and corrupt-original vs later-invalidated-order discrimination.
Empty-schema rejection and owned equivalence/allocation tests retain these guards.
Current small fixture106 validation allocations vs159 full clone; no skipped
invariant/final validation, history shortening or turn-budget increase.

## Evidence and limits

Independently built isolated1094 engine tests/1815 named normal PASS;110 relevant
engine tests/181 named actual races,690 consumer/freeze normal/668 actual consumer
races and9 actual TEMP-SQL source-CAS/rollback/restart/receipt/foreign-canary/army-
order races PASS/no SKIP. Hostile verifier guard actual race passes. Vet/build and
source/ownership review pass. Freeze540 updates two existing hashes only, with
unchanged paths/roots/allowlist. The same two isolated fullgame failure bodies
persist; diplomatic row2 remains GREEN, broader WIP third failure not waived.

Three warm CPU-only9800 samples: full Noop request stages39.74–40.91ms uncached
post-fog vs34.65–36.17ms reuse; uncached concrete projection18.17–19.28ms/~8.27MB/
~31400allocations. Prior independently published baseline projection48.80–51.87ms/
~36MB/~825k allocations included redundant validated Tile JSON reparsing. This is
not DB/auth/network/native annual/terminal-game/WHOLE AI-turn acceptance or default
activation. No original CTP2 defect is attributed to this Go ownership optimization.
