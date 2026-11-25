# Huge map, seven AI countries, full turn latency

- [x] Start fixed-seed 9,800-cell baseline with seven distinct AI countries plus human and neutral; retain ordinary receipts and authoritative hashes. Profiling the earlier one-country trace implicated JSON round trips for native cell object inventories.
- [x] Remove repeated cell inventory serialization for short, already typed values; `TestOwnedCellObjectInventoryCopy` reproduced 137 allocations and now passes a ten-allocation ceiling with codec equality and independent roster storage. Oversized or noncanonical input retains the codec path.
- [x] Reduce redundant streaming JSON work in native proof and economy cache decoders. Typed decoding still checks the entire JSON input, including all nested codecs. The benchmark envelope dropped from 70/88 allocations respectively to below 16. Unknown, duplicate, missing, null or escaped field names retain strict decoding.
- [ ] Profile and optimize remaining command, observation, callback, scheduling and persistence costs without changing decisions or disabling any features.
- [ ] Compare full deterministic traces and verify human pass through next playable human turn takes <500 ms over multiple turns including established empires; do not count startup, shorten turns or substitute a per-action microbenchmark.
