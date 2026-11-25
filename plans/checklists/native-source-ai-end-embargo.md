# Native source AI-recipient End Embargo

- [x] Trace `EndEmbargo_ProposalResponseEvent`, generic PRE priority/order, source `ResponseEvent`, and released policy records.
- [x] RED/GREEN: source winner and response priority, exact AI-recipient window, missing recipient facts, and locked receipt/work matching.
- [x] Reuse the published sender queue and ordinary receiver response. Continue at the sender's TAIL without selecting the recipient's turn; keep accepted and rejected outcomes distinct.
- [x] Run focused normal/race tests, vet, and diff checks. No new AI integration/E2E or freeze changes.
- [ ] Production activation evidence: demonstrate a genuine AI-to-AI End Embargo offer from a live source turn, then the recipient's Driver → locked gateway → ordinary event, receipt replay, and sender continuation after reload. Unit fixtures do not establish this.
- [ ] AI-recipient Peace/Map, End Embargo gold/reciprocal counters, unknown recipient facts, non-source incoming histories, broader modes, and full-game parity remain outside this slice.
