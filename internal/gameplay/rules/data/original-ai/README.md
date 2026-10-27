# Original CTP2 AI schemas

These six `.cdb` files are exact schema-source copies from the supplied
`ctp2/ctp2_source_code/ctp2_code/gs/newdb/` release. They are schema definitions,
not retail AI strategy values and not new C++ implementation code. Preserve the
source project's licensing terms; the files are covered by the existing source
release context, not newly authored game assets.

Go's `embed` package includes them for the Go-only original-AI parser. Tests pin
each original SHA-256 and additionally compare every copy with its read-only
local source when that tree is available. The pinned checks and synthetic tests
still run without an installed game/source tree. `.gitattributes` prevents Git
newline conversion from changing the schema bytes.
No C++ compiler, generated binary oracle or external language is used by the
implementation or test suite.

Do not replace these with the Apolyton Edition schemas/data. The local directory
named `ctp2_released_game` contains AI data with explicit post-retail changes;
matching a directory name or a schema is not proof of vanilla data provenance.

Covered record types: UnitBuildList, BuildingBuildList, WonderBuildList,
AdvanceList, ImprovementList, BuildListSequence, Goal, Strategy, Personality,
Diplomacy, DiplomacyProposal and DiplomacyThreat. `interactions.txt` is design
prose, not another record database. `diplomacy-test.txt` is not the production
policy table.
