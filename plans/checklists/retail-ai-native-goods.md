# Source goods data and world-value authority

Source: ResourceRecord::Init/Parse; Cell::GetFoodProduced/GetShieldsProduced/GetGoldProduced; World::ComputeGoodsValues (wldgen.cpp872–938). Required dependency for real resource counts, route eligibility/income and ordinary full trade lifecycle.

- [x] Read actual goods.txt/Const.txt and source constructors/world formula/call sites; values are captured at actual initial map setup, not recomputed after goods removal.
- [x] Missing-API RED/GREEN: explicit closed original goods data, source ordinals/defaults and exact bounds; original whitespace token parser fixes inline runtime RED. Selected22 records verified; initial24 expectation corrected as a fixture error.
- [x] Missing-API RED/GREEN: ONE genuine complete fresh-world retained value array, context/probe/once/unknown rejection, empty and nonuniform distribution, absent Max+1=1.05. Real four-mode startup omission runtime RED fixed BEFORE source0/players; same actual global RNG and canonical restart verified.
- [x] Source review correction: actual Cell.cpp312–419 does NOT add ResourceRecord numeric getters to cell yields. Regression stays unchanged with/without pinned good; no invented bonus or false source-bug claim.
- [x] Readonly canonical scalar getter, deep clone/restart/strict root/context/probe/once/unknown tests; current good removal does not reconstruct retained prices.
- [x] Source/parser/call-site review; AI-094 original missing-resource route guard documented separately, current selected route body already fails closed. Callback-completed empty-world backfill runtime RED fixed with RecalculatedTurn guard; no fabricated source-cell bonus.
- [x] Full selected repository/actual TEMP PostgreSQL, seven full affected races, vet and exact516 freeze; normal-hook atomic commit.
- [ ] Join full current city resource collection/distance cache/route creation/value/income/source-event/controller acceptance. Data/world/cell increments alone do not complete trade.
