# Controller digest spelling predicate

`controllerHashValid` recognizes precisely 64 lowercase hexadecimal ASCII bytes.
The prior length check, Unicode lowercase comparison and `hex.DecodeString`
accepted exactly that language. A bounded byte loop removes an otherwise unused
32-byte decoded digest allocation. Actual SHA-256 comparisons, current identity,
work CAS, source/world/factory bindings, cancellation and second validation are
unchanged; this is neither checksum verification nor an admission cache.

TDD evidence: `.git/verification/controller-hash-predicate/`. The old implementation
fails the allocation contract at 1 allocation; the new predicate passes at 0.
A frozen original oracle covers all 256 byte replacements at each of 64 positions,
length bounds, Unicode/invalid UTF-8, 16-reader races and 75,448 fuzz executions.
Normal valid-input benchmarks: 90–95 ns/32 B/1 allocation -> 23 ns/0 B/0 allocations.
These are predicate measurements, not request or turn performance claims.

The full 556-top AI normal inventory passed with source assets and both test SQL
DSNs, without skips. Controller/checkpoint/diplomacy consumers passed 41 tops /
152 named race tests. The unchanged 2050-negotiation history still times out at
45 seconds under race and remains an uncredited failure. Whole 9800-cell requests,
four-mode turns, actual native Driver/defaults and full AI parity remain open.

Self-review: every accepted old string is fixed-length, case-invariant and decoded
by the ASCII hex decoder; uppercase A–F fails the old lowercase comparison and
all other bytes fail the old hex decoder. Therefore the byte predicate neither
widens nor narrows admission. No caller, public API, gameplay state or error path
was changed. This is a Go implementation optimization, not a newly discovered
original CTP2 bug.
