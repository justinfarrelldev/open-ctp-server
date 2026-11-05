# SERVER-JSON-001 — nonobject transit unit inspection

This is a pre-existing Go server defect, not an original CTP2 AI/source bug.
Do not add it to the retail AI flaw count.

Canonical admission of `{"units":[[1,2]]}` reached the optional transit-field
scanner. It consumed an arbitrary unit token without verifying an object, then
assumed the next token was a string key. An array's numeric/bool token caused
an unchecked interface-conversion panic. The unchanged committed parent reproduces
this through DecodeCanonicalStateJSON, before any command/body/ID/RNG execution.
An earlier single-element `[1]` probe returned an error and did not expose it;
the full-decoder fuzz seed with two elements did.

The scanner now only inspects object units, as the other optional unit scanners
already do. Nonobjects proceed to ordinary typed Unit decoding/invariants, which
reject malformed arrays/scalars/null units. No saved repair, birth/history/default
or native transit state is invented. All actual object duplicate/null/alias,
multiple-unit-envelope and source transit guards remain unchanged.

The negative matrix includes numeric, boolean, null, object and string arrays,
single-element arrays and scalar/null units. Native/legacy restart/raw-key tests
and full canonical source-guard comparisons verify legitimate bytes unchanged.
Detailed checks and publication evidence are tracked in the plan checklist and
`/tmp/ctp-ai-parity-recovery/transit-json-*`.
