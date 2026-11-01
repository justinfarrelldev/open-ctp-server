# Source goods catalog and retained world values

Explicit optional `RuntimeRules.NativeGoods` (`ctp2-source-goods-v1`) captures source-order ResourceRecord Food/Production/Gold getters and the exact MIN_GOOD_VALUE/MAX_GOOD_VALUE constants, with byte hashes. Missing getter fields retain generated0, not legacy yield/default guesses. The token-aware parser accepts original whitespace/inline fields, rejects duplicate/unknown/block/numeric malformed shapes, and preserves source ordinals. The selected installation has22 records, first TERRAIN_ARCTIC_MOUNTAIN_GOOD_ONE Gold1/Food0/Production0, min.01/max.05. This is content-pinned source evidence, not vendor certification.

## One actual world cache

`State.NativeGoodValues` is the sole captured World::m_goodValue array, distinct from source ResourceRecord numeric fields. World::ComputeGoodsValues (`wldgen.cpp:872–938`) counts actual initial map occurrences, finds maximum count and assigns min+(1-count/maxCount)*(max-min). A missing good receives max+1; for the selected constants that is1.05, not0 or.06. The empty world never divides by zero. Literal3/1/0 counts yield .01/.036666666666666674/1.05.

The shared fresh constructor accepts only a complete unique bounded canonical grid, before objects/cities/events; it does not hydrate old, live, partial, observed or loaded missing history. Unknown actual good IDs/cancellation/probes/duplicate/overflow/missing topology reject without publication. The context-aware economy-world constructor shares the same leaf and preserves an already genuinely created goods array rather than deleting/recomputing it. Existing constructor APIs remain compatible.

Real gameplay setup invokes the goods constructor after generated terrain/ruins and BEFORE source0, participants or units. All four native startup modes now retain that actual array and restart it canonically. The same seeded setup without this optional profile has identical global RetailRNG state: capture uses no IDs/events/work/resources or random draws. No default/importer/controller is switched.

`SourceGoodValue` is a canonical-side scalar getter, not a chooser API or permission seal. It validates the retained rules/record/value binding and never reconstructs from current map goods. Source ComputeGoodsValues has only its initial map-setup call in the supplied source search; later ClearGoods therefore leaves captured prices unchanged. Missing old history stays unknown. Deep state clones own the array and runtime cache reads own their static records. Closed state/profile codecs reject null/alias/duplicate/unknown/missing data.

## Do not invent cell bonuses

Source review corrected the initial planned cell-yield interpretation: `Cell.cpp:312–419` adds terrain/city/river and actual DB improvement bonuses, but does not read ResourceRecord Food/Production/Gold. This implementation deliberately adds no good-record cell-yield bonus. A prepared actual native economic cell regression remains equal with and without the good, even when pinned ResourceRecord Gold is nonzero. That is not an original bug or an invented runtime RED.

## Tests, evidence and remaining scope

Persistent logs `/home/justi/Projects/ctp-ai-parity-recovery/goods-*` record metadata/world missing-API REDs, genuine inline-parser and actual-startup-omission runtime failures, then GREEN. The selected record-count expectation24 was a fixture mistake corrected against the actual22 records, not a source defect. Additional strict-envelope, constructor failure, runtime cache ownership and no-invented-yield review cases passed directly. A further actual runtime RED caught a recalculated but otherwise empty world being accepted as fresh; the constructor now also rejects RecalculatedTurn!=0, without changing existing old pins. Exact source formula/literals and actual startup/restart are evidence, not comparison of a new implementation with itself as an independent parity oracle.

Full selected repository tests with actual TEMP PostgreSQL, seven full affected race suites, vet and exact516-entry production freeze pass; normal hook unchanged. This proves the catalog/value/startup boundary, not a completed trade controller or native game.

Current city collecting/selling/buying counters, actual good-distance source search/cache, guarded resource-route creation (AI-094), route path/cell/endpoint lifecycle (AI-089/090), actual income/piracy/infection/death/global source dispatch, all40/45 families and full native-game/whole-turn huge-map acceptance remain required. Do not expose the actual world-value cache as an observer's hidden-global-good census; any AI estimate must be independently authorized/labelled and route mechanics must use the same ordinary human/AI authority.
