# Proven native-key absence admission

Performance only, based on an explicit one-sided proof. A successful typed decode
alone does not erase duplicate/null/aliased native envelopes or authorize history.

## Proof and boundary

The fast candidate must be an ASCII, escape-free object containing no protected
quoted token anywhere, even as a value or unknown nested key. Protected root
names come from the actual raw-guard table; audited child names are explicit.
Unicode, escapes, malformed quoting, protected/uncertain data keep the original
path. No custom JSON parser or inferred profile/known-none value is introduced.

Only after the candidate passes **complete typed JSON decoding** may redundant
native raw-envelope scans be omitted. Typed errors rerun the original raw-first
path to preserve exact first errors. Typed success proves ordinary unit/container
shapes; absence proves no native predicate can find its protected envelope. The
normal JSON-semantic owned clone and every ValidateState check still execute.
Selected runtime profiles with missing history still reject. Apply's second
post-verifier admission is unchanged; this is not a callback/ownership shortcut.

A dedicated audit inventories literal guard dependencies and fingerprints reviewed
raw guard bodies. Any guard-body change requires renewed absence-proof review.
The typed Unit/State/container shape assumption is checked against custom codecs.
The two newer working raw roots and legacy exact HP variant are explicitly reviewed
without publishing their unrelated mechanics/profiles. No game data is retained;
only fixed key descriptors are prepared. False-positive matches use old behavior.

## Red / green / refactor

A genuine canonical legacy private-work state originally allocated605 times per
full decode. The RED initially measured605 versus605; GREEN188 normal/189 race
versus609 previous race allocations. The independent previous complete decoder
compares all output state, caller bytes and exact errors across legacy/native
constructors, malformed shapes, duplicate/aliased/null/escaped/Unicode/protected
keys, corrupt schema/pins and multiple envelopes. Returned work data is detached.

Differential fuzzing found SERVER-JSON-001 on the unchanged parent: array-shaped
units could panic in transit inspection. That Go defect was fixed/documented in
separate7f78e045, not reproduced here or counted as a CTP2 flaw. This closure was
advanced to that parent without changing its uncommitted artifacts. The audited
transit body now includes that fix. Subsequent bounded full-decoder differential
fuzz passed (12 executions; limited coverage, not exhaustive verification).

Three paired10-iteration full-decode samples with32KiB private data:
previous0.94–1.39ms/467KB/605–606allocations versus prepared0.64–0.83ms/272KB/
188allocations. Protected-key fallback samples overlap the original range; no
fallback speedup claim. These exclude SQL/network and whole-turn acceptance.

## Acceptance scope

Full1153top/2083named engine normal and522top/961named AI normal pass/no skips.
Relevant316top/540named engine races,893consumer and112top/207named complete
service races(actual TEMP SQL) pass/no skips;521top/960named AI races pass. Complete2050-round/>4096-event diplomacy race still exceeds45s; the
unchanged governor history passes21.81s at original45s/55s budgets. No history,
assertion, restart or budget was shortened or inflated. Sparse/dense9800 whole
turns, full native histories/factories and the whole AI goal remain open.

Source/ownership/error review, exact guard audit, freeze/vet/build/hook and mixed
publication evidence: `plans/checklists/request-efficiency.md` and
`/tmp/ctp-ai-parity-recovery/legacy-admission-*`.
