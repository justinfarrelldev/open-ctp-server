# Native bid knowledge without fabricated order outcomes

`CTPGoal::Pretest_Bid` uses only a rejection predicate: normal TestOrder results must not be ILLEGAL; cargo results must be neither ILLEGAL nor INVALID_TARGET. It does not require the controller to know the precise readiness/gold/target result.

The native order evaluator now separately projects its possible enum domain onto that source predicate. A known eligible normal actor proves a bid pass even when missing first-unit target intelligence, current action history or treasury prevents an exact OK/LACKS_GOLD/NEEDS_TARGET/INVALID_TARGET/NO_MOVEMENT result. The enum stays unknown and `BidResult()` stays nil. No first-unit identity, readiness, gold or ordinary command permission is invented.

Cargo preserves its different rejection set. Unknown valid vs invalid target remains an unknown bid; unknown ILLEGAL vs INVALID_TARGET proves a rejected bid because every possible outcome rejects. A review runtime RED caught lost certainty when OR-ing separate unknown rejection booleans; projection over possible enum outcomes fixes it without exponential world enumeration.

`OwnedOrderResult.BidPredicate` returns an owned optional boolean. `WithBidFacts` writes only the result's actual normal/cargo branch. The existing goal bid pretest accepts optional exact source predicates while retaining legacy enum fallback, and rejects contradictory known enum/predicate input. Both missing remain unknown. Surrounding actor/goal/snapshot/fuel/entry facts are still required; this is not a new authority or resource budget.

Tests first:

- Missing-field/API RED -> GREEN for unknown exact enum with independently certain pass, distinct cargo rejection semantics, actual owned observed targets/capabilities/readiness -> typed predicate -> native goal bid.
- Actual no first-unit/gold/action-history observation still has sufficient normal eligibility, without granting any action resources. Unknown cargo invalidity cannot borrow the normal proof. Output pointers are independent owned values.
- Literal native all-known control-flow oracle verifies both enum and corresponding bid predicate over65,536 gate/mode/actor combinations. Empty actors reject; unavailable eligibility stays unknown; conflicting enum/predicate facts error.
- Genuine cargo ILLEGAL-or-INVALID_TARGET knowledge runtime RED fixed. This was an implementation uncertainty-propagation bug, not an original CTP2 defect.

Source pretests/bids remain different from ALL-top-level execution readiness, ordinary target checks, actual gold/movement/fuel spending and full task/controller lifecycle. Those broader checklist requirements remain open; independent original-binary verification is deferred.
