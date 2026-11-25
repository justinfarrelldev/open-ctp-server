# Native route lifecycle — annual export shortages

On the selected native route lifecycle, the owning `CityBegin` callback now queues
unsupported outgoing resource routes for removal. It uses the city's actual
`BeginProduction` collection and retained outgoing endpoint order, not forecasts,
route value, or the destination's resources. Each commodity's collected supply
funds the first matching exports; later exports are marked for removal. The
callback appends `KillTradeRoute(SENDER_KILLED)` at global tail, in reverse order
of discovery. Older work stays ahead, and none of the marked routes are removed
before this city's income calculation or before their own callback executes.

The existing private source dispatcher and common route removal body consume
those retained events. They remove endpoint/cell references and selling/buying
counts, release the route cost from the actual payer's used freight, and apply
the existing first-trader death rule. The city and queue are one owned trial:
if the tail batch cannot fit, even the earlier `BuildFront` enqueue is rolled
back. No new command, planner permission, or alternate runner is introduced.

**Source check:** `Player.cpp:2091–2106` collects the resources;
`CityData.cpp:2155–2178` runs `CollectOtherTrade(FALSE)` after support/science
and before eating/growth. `CityData.cpp:1725–1754,1803–1834` checks collecting
against the outgoing selling count, queues the reverse dead list, then computes
route income while those handles remain live. `tradeevent.cpp:10–19` and
`Player.cpp:3439–3510` bind the removal and payer/trader callbacks. The fixture
uses the selected client release catalog and its `CARAVAN_COEF 0.04` convention.

The engine component fixture executes the ordinary route body, real city
collection/annual callbacks, canonical restart with pending work, and real tail
removals. It explicitly supplies earlier event-entry and supply history; it is
not a controller, SQL, or whole-turn acceptance test. RED on the baseline lacked
the two tail events and allowed the queue-exhaustion case to complete; both pass
with the callback binding. Focused engine/rules and new-test race checks pass.

Still open: activation/path changes, incoming consideration/payment failure,
ordinary-request retarget, the full observed foreign destination cohort and
ordinary governor `TradePlan` admission, and whole-governor acceptance.
