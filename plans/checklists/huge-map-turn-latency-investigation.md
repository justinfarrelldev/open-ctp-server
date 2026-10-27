# Huge-map turn latency investigation

Investigation/proposals only; no runtime implementation requested. Findings: [report](../../docs/huge-map-turn-latency-investigation.md).

- [x] Review existing latency reports, completed optimization plan, current map sizes and current turn/AI gateway.
- [x] Trace AI candidate generation, projected routing, visibility/inspection and persistence amplification.
- [x] Measure isolated offline scaling on synthetic, deterministic inputs without changing live games; profile AI planning and record time/cumulative allocations separately.
- [x] Compare relevant algorithms with released CTP2 AI, A*, vision and turn code.
- [x] Review findings for parity, deterministic tie-breaking, visibility and cache invalidation risks; correct the empire-distance call chain and distinguish visibility predicates.
- [x] Run existing AI, visibility and service suites; all pass.
- [x] Record evidence, prioritized fixes, validation requirements and unmeasured limitations.

Follow-up implementation must use RED → GREEN → REFACTOR and exact replay/candidate/projection equivalence tests; this investigation does not change gameplay code.
