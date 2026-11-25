# Research candidate forecasts

Gameplay snapshots advertise `candidate_research_forecasts` and include a `research.candidate_forecasts` list for the authenticated viewer's offered advances. Each entry identifies the viewer, candidate, revision, turn, and rules hash. A client must discard an entry when that identity no longer matches the snapshot or selected candidate. The entries are estimates from the current economy, not authorization to select research.

Highlighting the current target retains progress. Switching targets previews the pinned ordinary command rule: source research-command pins preserve progress; legacy pins reset it. Prices and rates use the shared research mechanics. At zero science an unfinished advance is stalled, not complete. Unavailable values are omitted. The candidate forecast withholds prices on legacy AI difficulty pins that would reveal a multiplier derived from other players' private strength; it does not change those pins or their execution behavior.
