# Source science arithmetic primitive

`nativeSourceScienceBalance` ports only the integer balance transition in
`Player.cpp:3936–3970`. It returns at most one deferred-grant intent. It does
not acquire an advance, run scripts, draw RNG, enqueue events, update gold
statistics, or certify a native callback/turn. Excess science remains banked.
The caller must bind the actual source science, research price, wonder result,
and queue, and publish its complete transition atomically.

## Excluded original defect: CTP-SUPPORT-002

`Sci.h:33–46` performs signed `m_level + delta` before checking overflow.
Moreover, its attempted `INT_MAX` fallback is followed by a separate negative
`newval` branch which can overwrite that fallback with zero. Signed overflow
is undefined; this primitive rejects negative and overflowing inputs before
addition rather than reproducing either behavior.

Tests cover below/at cost, large excess with only one grant intent, random
below-cost discovery, zero cost, and unsafe inputs. These scalar tests are not
original-work-CAS, SQL, lifecycle, positive script, or default-activation proof.
