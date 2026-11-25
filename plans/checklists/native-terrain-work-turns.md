# Annual native terrain work

- [x] Port `Player::BeginTurnImprovements`' affordable start prefix and global `ImprovementAddTurn` tail. Sort actual native work serials, not lexical IDs, and never charge an already-started job again.
- [x] Retain exact pending work/event identities. Queue `ImprovementComplete` only after the last real tick, then install the plain improvement in the source cell and update its movement and yield state.
- [x] Allow ordinary road and resource improvements during city Begin and funded birth when the retained rule record proves they cannot create an installation or trigger endgame/terraform behavior.
- [x] Basic payment test and ordinary road creation → source callbacks → reload → completed cell/movement test. No new AI integration or end-to-end test.
- [ ] Installation, terraform, Gaia objective, and autonomous governor placement decisions remain separate.
