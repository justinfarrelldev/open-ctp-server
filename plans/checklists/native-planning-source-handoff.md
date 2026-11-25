# Native planning replay handoff (08d5fa69)

- [x] Verify the retained ordinary replay and source End/Begin sequencing against the released source.
- [x] Capture a failing basic engine test for a real same-year hybrid planning handoff after replay.
- [x] Reuse the real End chain, retain the queued Begin, and preserve all remaining fail-closed transitions and sequential PASS.
- [x] Run targeted regressions and review the unstaged patch.

Joined: hybrid planning -> conflict at the next source slot when the selected human early-ended and has no conflict subturn. The actual End consumes its event and retains the real same-year Begin for the next actor. No year wrap, other conflict handoffs, planning timeout, or AI pending-outcome consumer is joined. The policy still counts active slot 0 and AI players in the early-end quorum; those participants do not acquire a new planning intent producer.
