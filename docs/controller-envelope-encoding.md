# Exact private controller envelope encoding

`prepareControllerComponentWork` still checks root/key/nonempty data, validates
hash spelling, recomputes SHA256 and compares the actual supplied digest BEFORE
encoding or writing the root. Identity, current work/CAS, source/factory checks
and the mandatory second post-verifier validation remain unchanged.

Only the encoding expression changes. For the existing exact two-field,
no-method/tag/type model, nonnil data of at most8MiB and64lowercase hex checksum,
`marshalControllerEnvelope` writes the original JSON field order and standard
base64 directly into one owned byte slice. Base64 and lowercase hex require no
JSON/HTML/string-separator escaping. The existing closed-model metadata guard
also protects this encoder; additional fields or methods disable the shortcut.
Nil data, other hash strings, unknown models and larger inputs use the actual
original `json.Marshal` path. The8MiB bound limits optimization/length arithmetic,
not accepted work size: larger inputs are not denied here.

There is no data cache, unsafe alias, race-check suppression, new permission or
source work authority. All output bytes are owned. This Go representation change
does not change CTP2 mechanics or add an original-flaw count.

## Evidence and limitations

`.git/verification/controller-envelope-encoding/` retains:

- Runtime allocation RED2->GREEN1 (race baseline3–4->1).
- Exact stdJSON byte/error oracle, all256hash bytes at64positions, binary/padding/
  nil/empty/HTML/control/invalidUTF8 cases, full8MiB and8MiB+1 fallback, output
  mutation/detachment and16 concurrent readers;144,717 differential fuzz cases.
- Frozen original ACTUAL caller comparisons for valid work, checksum/key/actor/
  sequence errors, unknown root fields, exact large-number lexemes and root/CAS
  chronology. Initial unsorted unknown-object fixture was correctly rejected by
  both versions; corrected canonical fixture passes. No admission was weakened.
-36related controller/canonical/work-CAS tests/155named races;562AI normal tops;
  native111/196named races;combat127/247,delivery19/73,receipt19/26 races; genuine
  configured readiness command/PostgreSQL leaves in all4modes, source/bothDSNs,
  no skips. These are bodies/components, not full source owner-years or Driver.

Same-host copy-kernel benchmarks:112B normal278–284ns/2alloc ->162–171ns/1alloc;
large normal CPU ranges overlap, so no general normal speedup is claimed. Race
112B5.86–5.94us ->2.23–2.36us;3584B82–86us ->62–67us;28672B571–582us ->464–479us,
all1alloc. These are envelope encoding measurements, not whole-request timing.

The unchanged2,050-negotiation/>4,096-event race test passed44.19s and44.30s,
then its third isolated repeat timed out45s (UNcredited). All use the original
45s test/55s wall limits and unchanged history/admission/assertions. Performance
is still unstable; whole sparse/dense9,800 requests/turns/all modes/native/default/
Driver/full-game and the full AI/six-issue goal remain open. No client, source
assets, live games, schema or deployment changes; no subagents.

Normal-hook atomic publication `0059022a` verified565 production Git blobs and
all real standard vet/build plus19 related published-model race tests. It kept
3169 unrelated staged entries and3780 working-file hashes unchanged, with separate
HEAD/index/working manifests565/573/729. Post-publication encoding races and
working freeze pass. No pre-commit hook was changed or bypassed. The third history
timeout remains uncredited and no whole-performance or full-goal gate was closed.
