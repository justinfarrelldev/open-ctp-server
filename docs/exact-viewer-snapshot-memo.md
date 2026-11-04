# Exact concrete viewer snapshot memo

Only deterministic `visibility.Projector` memoizes complete admitted snapshot
bytes. Its public one-field struct, constructors and method signature stay intact;
generic ProjectorFuncs callbacks are never cached. Authentication/authorization
remain outside this seam and still execute on every request/connection.

A hit requires the FULL events.Viewer game/player/account tuple, exact projector
override, SHA256 **and exact canonical bytes**. Revision alone, hash alone or raw
bytes alone cannot cross a viewer/freshness boundary. The first miss runs the
unchanged strict canonical decoder and viewer producer. Errors are not cached;
same-revision changed data must readmit. This is not work/body/history authority.

FIFO4 entries and8MiB total canonical/output/override payload (fixed metadata extra)
bound retention. Raw input, output and override string are owned; returns receive
independent output buffers and evicted roots are cleared. Disabled/oversized inputs
retain ordinary availability, never a new map/response limit. Expensive projection
occurs outside the mutex. Concurrent duplicate admissions keep only one entry.

## Review-found Go retention issue

A runtime allocation-identity RED proved a short override substring retained its
caller's arbitrarily large backing string outside the counted payload budget.
Admitted string keys now use strings.Clone, without allocating on warm lookups.
The test uses unsafe.StringData ONLY for pointer identity, never dereferencing,
converting or writing pointers; production has no unsafe code. This is a Go cache
ownership issue, not an original CTP2 defect or a gameplay privacy grant.

Five tests cover complete viewer/private overrides, same-revision changed facts,
raw/hash collision safety, malformed/error/disabled/oversized paths, FIFO bounds,
input/output/string ownership and concurrent independent returns. Isolated690
consumer/freeze normal and668 actual consumer races,9 actual TEMP-SQL source-CAS/
rollback/restart/receipt/foreign-canary/army-order races PASS/no SKIP; vet/build and
source/ownership review pass. Freeze539→540 declares only the new helper, unchanged
roots/allowlist. Generic callbacks and all untrusted/final validation remain.

Three warm CPU-only9800 projection samples:48.80–51.87ms/~36MB/~825k allocations
uncached vs0.284–0.319ms/9728B/1 allocation admitted reuse. Canonical bytes are
ALREADY fetched; this excludes authentication/DB/TOAST/network, changed revisions,
native annual pipelines, terminal games and WHOLE AI-turn acceptance. Further
uncommitted clone/routing work is not attributed to this independently buildable
commit. Full performance/native AI objective and activation remain open.
