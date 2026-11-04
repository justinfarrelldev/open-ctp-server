# Canonical source-envelope preparation

Performance-only consolidation of the ten established raw admission guards. No
new source profile, native history, controller grant, callback or mechanics is
introduced. Independent verification is excluded; self-review is not.

## Exact boundary

Previously each guard tokenized the complete state, allocating/copying large
unrelated rules definitions. One root scan now builds only relevant envelopes for
each unchanged guard. Keep original field order, duplicate occurrences, decoded
key spelling and raw child bytes. A map/unmarshal/remarshal would incorrectly
lose duplicate/last-field attacks. Every original guard runs in its original order,
then all typed codecs, ValidateState and owned normalization remain unchanged.

Selection uses the union of EqualFold and ToLower: the existing guards use both
Unicode rules. Each guard still decides its own legality. Merely selecting an
extra uncertain field is not accepting it or manufacturing a native value.
The strict projection helper still rejects malformed/nonobject/trailing roots.
Its separate decode wrapper falls back to the original
complete guard pass. This preserves the original first error and typed-decoder
failure ordering; it is not an invalid-input optimization. A real review regression
caught an EOF/error-label change before publication; fallback restores it.

The ten dependencies are protocol; world goods; trade pool/units; unit movement;
unit health; tile environment; pollution; source turn; unit transit; and physical/
observer/lifecycle/army roots. Future guards must declare all raw dependencies.
Newer uncommitted native diplomacy/map-intelligence guards remain separate work.
The broader working twelve-guard selection and its existing CPU gate are retained,
not silently published as part of this isolated ten-guard change.

No retained game-data cache, borrowed mutation or callback shortcut. Temporary
projections can copy shared relevant arrays to several guards; this is not a
claim of reduced peak memory for all dense native inputs. Total allocation and
CPU for unrelated large roots are the demonstrated improvements.

## Red / green / refactor and verification

* Actual runtime allocation-byte RED:1MiB unrelated root payload copied through
  ten guards52.5MB/op versus5.25MB for one root pass. GREEN projected pass5.26MB.
  The gate uses allocations, not a fragile CPU timing assertion.
* Frozen independent ten-guard oracle, complete old decoding pipeline, ten valid
  native/legacy constructor states and last-field attacks compare complete states
  and failures. Corpus includes null, duplicate, case, Unicode folds, escaped keys,
  nested-only markers, malformed/trailing/nonobject input and invalid unit shapes.
* An exploratory malformed-unit panic suspicion did not reproduce on the parent.
  The negative shapes already rejected; no original-source or Go defect is claimed
  for that experiment. The first-error regression above is a Go optimization bug,
  not a new CTP2 AI flaw.

Three paired five-iteration1MiB guard-kernel samples, including all ten guards:
original48.9–49.4ms/52.5MB/491allocations versus projected4.84–5.30ms/5.26MB/
191allocations. These are not full decode, SQL, projection or whole-turn measures.

The unchanged governor evicted-rejection full-history race passes27.05s under the
original45s test/55s outer bounds (previous queued-only closure44.72s). The entire
2050-round/>4096-event diplomacy race still exceeds45s. Do not shorten history,
remove restarts/assertions or inflate budgets to mark that requirement complete.

Final isolated inventories:1135top/2042named engine normal,266top/436named relevant
engine races,893consumer races and complete112top/207named service races (actual
TEMP SQL), no skips. Freeze551/vet/build pass. Existing queue allocation sampling
under race-instrumented sync.Pool exposed noise with five samples;1024 samples
keep the SAME +8 allocation gate and three repeated races pass. No assertion,
history or deadline was weakened. Mixed twelve-guard strict/differential races,
all8 HTTP/cell SQL mode cases and working freeze667 pass. Final governor26.39s.

Detailed exact inventories, normal hook/publication and integrated-WIP evidence
are recorded in `plans/checklists/request-efficiency.md` and
`/tmp/ctp-ai-parity-recovery/root-json-*`. Full sparse/dense9800 whole-turn/all-mode
SQL/privacy/global RNG acceptance and full AI parity remain open.
