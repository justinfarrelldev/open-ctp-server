# Source-owned nuclear arsenal arithmetic checkpoint

`ai.sourceOwnerNuclearCount` reads only the complete owned physical unit/army/cargo observation and pinned original unit flags. It follows `ArmyData::CountNuclearUnits` (`ArmyData.cpp:8581–8597`): direct army members plus their direct cargo. It never treats observed foreign units or a visible map census as owned arsenal authority. Missing own roster/type/class data stays unknown; duplicate or contradictory membership rejects; the input is unchanged and cancellation is honored.

The original `MapAnalysis` accumulates nuclear totals in `Sint16Vector` (`mapanalysis.h:303`, `mapanalysis.cpp:225,277,1009–1011`). The reader excludes this overflow bug: its signed64 sum is bounded by distinct actual owned IDs, with a32768-weapon regression. Direct-cargo, foreign-intelligence counterfactual, unknown-data, empty-roster and cancellation tests cover the reader.

This commit checkpoints the independently buildable numeric dependency only. The wider unpublished native Map integration has separate actual source-factory/original-work-CAS/every-command-restart and four-mode PostgreSQL evidence, but it is not included or certified by this checkpoint. Neither this helper nor its tests grant callback/launch/mutation authority or prove that the six nuclear acceptance failures or full AI lifecycle are fixed.
