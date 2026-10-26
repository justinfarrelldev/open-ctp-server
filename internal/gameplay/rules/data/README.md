# Original CTP2 barbarian risks

`retail-risks.txt` is the original installation's `ctp2_data/default/gamedata/risks.txt`, with line endings/trailing whitespace normalized. `RetailRiskProfiles` embeds and validates these four source-ordered records.

Do not substitute the `risks.txt` in the repository's released-game directory: it carries explicit post-2003 modifications. In particular, the original yearly probabilities are 0%, 4%, 6%, and 10%; the original spontaneous caps are 0, 2, 2, and 2, with counts drawn as `Next(cap-1)+1`.

`retail_risk_test.go` verifies every parsed value against the original installation when `CTPCLIENT` is present. Executable semantics are in `ctp2/ctp2_source_code/ctp2_code/gs/gameobj/barbarians.cpp` and `GoodyHuts.cpp`.
