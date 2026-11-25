# Original RNG at the authoritative command gateway

- [x] Source: `gs/utility/RandGen.cpp` supplies one subtractive stream. Native boot seeds it once; ordinary and AI requests share it and keep its full validated state in the canonical save.
- [x] RED/GREEN: a well-shaped but modified continuation, reset, or rewind is rejected; actual successive draws (including range one) remain valid.
- [x] Gate all successful engine command exits against the same pre-command generator, including queued resolution and terminal callbacks, before returning a state, event, or receipt. Bound replay work and check cancellation. Startup can create the stream; a command cannot add, remove, or reseed it.
- [x] Preserve existing legacy streams and the selected controller-neutral cost/start policy. Do not consult hidden opponents to decide the cost for a selected native controller.
- [x] Bind special-action draws to the actual transactional state instead of a captured root; reject legacy-domain advancement beside the selected shared generator. Check fixed primitive/draw/reload vectors, no-cheat pin/physics and existing TEMP SQL receipts.
- [ ] Exact draw counts for unimplemented callbacks and full-game deterministic acceptance are separate; stream continuation alone is not original executable verification.
