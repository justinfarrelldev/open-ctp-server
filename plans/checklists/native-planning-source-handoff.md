# Native planning replay handoff (08d5fa69)

- [x] Verify the retained ordinary replay and source End/Begin sequencing against the released source.
- [x] Capture a failing basic engine test for a real same-year hybrid planning handoff after replay.
- [x] Reuse the real End chain, retain the queued Begin, and preserve all remaining fail-closed transitions and sequential PASS.
- [x] Run targeted regressions and review the unstaged patch.

Joined: hybrid planning -> conflict at the next source slot when the selected human early-ended and has no conflict subturn. The actual End consumes its event and retains the real same-year Begin for the next actor.

## Ordinary hybrid conflict PASS follow-on

- [x] Check `NewTurnCount::StartNextPlayer` and `SelectedItem::NextPlayer`: End, next live slot, then enqueue the real Begin.
- [x] Reproduce the rejection of a same-year human PASS after hybrid planning enters conflict.
- [x] Admit only a same-component human PASS with the actual next positive source slot; keep phase selection and source handoff separate.
- [x] Check that an intervening live source slot and the last conflict PASS still fail atomically; rerun old-year replay and sequential/long-turn regressions.

## Human planning to the next source year

- [x] Verify `NewTurnCount::StartNextPlayer` and `TurnCntEvent` order: End the last normal actor, select neutral 0, run StartNewYear, queue neutral Begin; only neutral's own End queues the first human Begin in the next server epoch.
- [x] Reproduce the neutral-quorum stall in simultaneous and no-conflict hybrid after accepted ordinary intents.
- [x] In an all-human civilization roster, honor real human close intents after locked old-year replay; retain the original receipt. Neutral keeps its source turn and requires independent source-bound AI work.
- [x] Check old-year execution/rejection history, canonical resume, neutral Director End, and atomic rejection of stale human inputs, unbound PASS, missing peer Begin and pending AI outcomes.

## Same-year cross-component conflict PASS

- [x] Verify source order: `NewTurnCount::StartNextPlayer` runs End before `SelectedItem::NextPlayer` selects the next live slot and queues Begin. Slot 0 is only selected after the last positive slot.
- [x] RED: reproduce the cross-component PASS refusal and the neutral planning quorum stall.
- [x] GREEN: join only the genuine next human source slot; retain neutral in the source ring and reject queued outcomes, live intervening slots and missing End receipts.
- [x] Review and run engine, turn-policy and worker basic regressions and focused race tests without AI integration or end-to-end tests.

Joined: a same-year ordinary human PASS from the last actor of one conflict component to the first human of the next component, when earlier members have current-year source End receipts and actual next-slot selection agrees with policy. The original PASS owns the receipt and the next Begin remains queued with source arguments. All-human civilization planning can reach this path with real neutral slot 0 present, as long as no policy war involves neutral. Neutral submits no intent and takes no subturn here.

Still unjoined: final conflict PASS to neutral/next-year planning, mixed human/AI civilization planning, conflicts involving neutral, unselected ordinary-body admission, planning expiry and the queued AI outcome consumer. Component orders that disagree with live source order fail closed. The component fixtures position incoming actors after their Begin prefix and prove End/queued Begin chronology, not full Begin availability. The annual positive fixture still covers only one human civilization plus real neutral slot 0.
