# Preserve copied nil rule references without rebuilding them

`rules.cloneRulesValue` still makes an exact owned Go copy of the closed runtime
model. It is not JSON normalization, permission checking or cached admission.

The original cloner bulk-copied struct rows, then recursively copied and wrote
back even nil slices/maps/pointers. Standalone reference-bearing structs also
allocated a temporary when every mutable reference was nil. The new path skips
only those already-copied nil fields and allocates a standalone struct lazily,
when an actual mutable reference needs repair. Nonnil empty references retain
the original cloning path. Nested structs and unknown future kinds recurse as
before; no unsafe offsets or reflected method/codec bypass was introduced.

The source/destination row array, nonnil nested storage and public caller results
remain owned. A returned scalar/nil-only reflected struct is copied by its caller,
just as the original cloner already handled scalar-only structs. Nil markers do
not become initialized empty native histories. Actor/source/world/current pin,
original-work CAS, locked factories and the second post-verifier validation are
unchanged. No CTP2 mechanic or original flaw count changed.

## Evidence

`.git/verification/rules-nil-reference/` retains allocation RED1->GREEN0, a frozen
original recursive oracle, every registered closed-model struct with five mixed
nil/empty/full masks, invalidUTF8 and exact nonfinite/negative-zero scalar bits,
all-field ownership checks,16 concurrent readers and150,796 differential fuzz
executions. Existing all-field mutation tests remain unchanged.

Same-host component measurements (not whole-request/turn acceptance):

- Nil-only struct normal79–80ns/96B/1alloc ->15–16ns/0B/0alloc;
  race534–551ns ->131–134ns.
-128 sparse reference rows normal7.4–8.6us ->4.6–5.0us, same18alloc;
  race82.6–83.2us ->45.7–46.2us.
- Actual selected retail catalog clone race1.82–1.85ms ->1.71–1.73ms;
 3034->3033alloc. Catalog parsing/setup is outside timing.

Full334 rules race tops pass; native111/196 named races, AI556 normal tops,
combat127/247, delivery19/73 and receipt19/26 races pass. Four genuine configured
source-readiness command/PostgreSQL leaves pass with both disposable DSNs and
selected assets, no skips. They are readiness bodies, not complete owner-years
or AI Driver/default/full-game proof.

The unchanged2,050-negotiation/>4,096-event race test passed44.80s on this working
code under the original45s test/55s wall limits, then its exact isolated repeat
also timed out45s (uncredited). The immediately preceding code likewise passed
44.87s once then timed out on repeat; a stable whole-history speedup is **not
proved** by these close timings. No deadline/history/assertion/admission
was shortened or relaxed. Whole sparse/dense9,800 requests/turns/all modes/native
Driver/default/full-game and the full AI/six-issue goal remain open.

Normal-hook atomic publication `6052e95b` verified the same564 production Git
blobs with all standard vet/build and focused rules races; it preserved3166
unrelated staged entries and3774 working-file hashes. HEAD/index/working manifests
remain distinct at564/572/728. Post-publication ownership races and working freeze
pass. No hook was modified or bypassed; no native dependency/Driver/default or
whole-history gate was checked off by publishing this bounded copy change.
