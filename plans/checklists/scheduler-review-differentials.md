# Scheduler review differential controls

- [x] Compare ordered, one-row Explore validation (no producer or seal) to batched validation with a bad numeric priority before an incompatible knowledge field. The two faults report distinct errors. Removing the batched priority comparison incorrectly returned the later knowledge error.
- [x] Fork the captured slot under a distinct game identity. Reissue the predecessor, Sort and successor checkpoints for the tested link; reorder Explore evidence for the other window. Require replacement before the concurrent subtests, then compare each game's valid and damaged reads to its own oracle. Removing the Sort successor comparison accepted damaged bytes that uncached replay rejected.
- [x] Decode callback worlds and compile runtimes independently for each arm and its untouched baseline. Check caller inputs immediately after each run, and compare guarded and private results. Injected nested writes before publication failed with `mutated caller world` and `mutated caller runtime`.
- [x] At ordinal two, a polling dispatcher changes the background trial's idle slot. Require the full scheduler error and the first frame still installed. Removing the dispatcher side of the uninterrupted-context check admitted ordinal two on both the small fixture and the capture.

Run the engine tests with `A=$(git rev-parse --path-format=absolute --git-common-dir)/verification/huge-seven`, `CTP_ESTABLISHED_MOVE_CAPTURE` and `CTP_VALIDATION_CAPTURE` set to `$A/established-ai/state97.json`, `CTP_PRIVATE_FIFO_CAPTURES=$A/no-borrow-callback-ai97` and `CTP_POLICY_FRAME_CAPTURES=$A/strategic-frames-ai97`. The small `TestMixedPolicyOrdinalRunReopensAfterPoll` needs no captures. No rules or scheduler behavior changed.

Focused mutation, green and capture-backed race logs: `$A/scheduler-review-differentials/{red,green,race}.log`.
