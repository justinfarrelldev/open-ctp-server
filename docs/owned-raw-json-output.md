# Reuse owned stdlib RawMessage output

`jsoncopy.CodecCopy` formerly marshaled an exact `json.RawMessage`, then unmarshaled
those bytes into another RawMessage. For this one exact standard-library type,
the second operation only repeats syntax validation and copies identical bytes.
The copier now returns `json.RawMessage(raw)` from the SAME successful Marshal.
It does not return/borrow the input bytes or waive their validation.

## Source proof and boundary

Reviewed Go1.23 encoding/json:
* `encode.go::Marshal` validates via the encoder and copies its buffer with
  `append([]byte(nil), e.Bytes()...)` before returning it to the caller.
* `marshalerEncoder/addrMarshalerEncoder` call `appendCompact`, preserving HTML and
  U+2028/U+2029 escaping. `indent.go::appendCompact` checks scanner EOF/errors.
* `stream.go::RawMessage.MarshalJSON` returns literal null for a nil value;
  `(*RawMessage).UnmarshalJSON` merely appends the supplied bytes to owned storage.

Thus successful Marshal output is already owned, compact/escaped and syntax
checked. Unmarshaling it into a NEW RawMessage changes neither bytes nor knownness.
Only exact value-type RawMessage takes this exception. Pointers, aliases and other
custom/map/interface codecs retain their existing actual codec path. Enclosing
omitempty, nil/empty/null behavior, integer/float lexemes, invalid UTF8 handling,
error labels and field ownership are preserved by the full stdlib oracle.

No game-data cache, actor/work/source/factory permission or validation approval is
created. Canonical untrusted guards, complete state validation/normalization,
Apply's second post-verifier admission, full queued copies, rollback, private
controller checks and public receipt/projector contracts are unchanged. No CTP2
mechanic or original flaw is changed; this is Go representation processing only.

## Red / green / verification

Runtime original6alloc versus actual6 RED; optimized exact codec3alloc versus7old
in three focused race repetitions (non-race benchmark2vs6). Complete original
marshal/unmarshal output/error comparisons cover nil/empty/null/whitespace/HTML/
Unicode separators/invalid UTF8/large numeric lexemes/malformed/trailing input,
addressable/pointer fallbacks, nested slices/enclosing omission and encoder-pool
ownership. Differential fuzz ran86816 executions/5seconds, six seeds and82new
interesting inputs, without a mismatch; finite fuzzing is not an exhaustive proof.

Three100-iteration samples of a private-style raw JSON body: original73-123us,
19.2KB,6alloc versus owned31-34us,9.6KB,2alloc. These are raw-codec kernels, not
whole-turn/request/SQL/native activation results. The unchanged2050-round diplomacy
race STILL times out at45s after a warm rerun; the initial outer55s compile timeout
also remains a failure. No larger deadline/history shortening/assertion weakening.
Full1155top/2085named engine normal, complete AI536top/984named normal and
533top/977named AI race inventory pass except the explicitly open full-history
race. Selected engine ownership/raw/control/queue races and complete consumer/
actual SQL service races pass. In the current mixed project, all shared copier
races (three runs), owned execution/control/queue regressions, all8 HTTP/cell TEMP
SQL cases, vet/build and unchanged-scope freeze674 pass without skips. Tests and
source stay in this repository; subsequent work uses this repository and Git
directly, without auxiliary recovery projects or worktrees. Local verification
logs are ordinary Git-local metadata under `.git/verification/raw-json`.

Remaining performance/provider/fog/planning/queued-owner/full9800 whole-turn gates
and the entire AI-parity objective remain open. User priority stays performance
FIRST, then combat using the full client combat specification, then complete AI.
No client/deployment changes or goal-completion claim.
