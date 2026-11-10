# Canonical controller-envelope decoding

Pure representation work under `plans/request-efficiency.md`; full AI, all six
issues and whole-history/whole-turn gates remain mandatory. No subagents.

- [x] RED: exact emitted envelope must avoid the general JSON decoder's allocation budget; preserve independent strict-decoder value/error oracle.
- [x] GREEN: recognize only the exact two-field emitted ASCII/base64 shape; uncertain bytes retain original strict decoder and error order. Owned bytes, current digest/length checks, FIFO and context boundaries unchanged.
- [x] Refactor/review: malformed/escape/Unicode/duplicate/unknown/case/null/order/padding/newline/invalid-base64/size/hash cases, owned/concurrent reads and fuzz differential.
- [x] Measure cold envelope components and rerun unchanged full2050 race45s gate; do not equate component improvement with whole-test acceptance.
- [x] Affected controller/AI/engine/SQL regressions, freeze/vet/build and coherent unchanged-hook atomic publication. No source/world/CAS/factory/admission authority caching.

Evidence `.git/verification/canonical-controller-envelope/`: RED17 -> GREEN6alloc;
97,757 +57,465 fuzz; independent strict-decoder/validator and exhaustive byte/padding
oracle;16-reader ownership;553 current AI normal tops/no skips. Baseline and first
optimized2050 race STILL45s timeout, uncredited, no whole-history speedup claim.
Final unprofiled2050 race also still45s timeout, not credited. Genuine readiness
three-body SQL race leaves pass all4modes; not native full-year/Driver acceptance.
Working freeze722/vet-all/build-all and candidate HEAD563 Git-blob/full standard
vet/build/focused race pass. Initial all-Go overlay hit ARG_MAX; minimal SAME
Git-blob overlay retains identical code without oversized trim-path arguments.
HEAD-only vet also exposed the separately repaired published scalar-model test
WIP dependency; actual combat coverage is preserved in its working companion.
Publication/index/worktree/hook evidence: `publication-audit.json` in evidence dir.
No original CTP2 bug identified by this pure representation change.
[Details](../../docs/canonical-controller-envelope.md).
