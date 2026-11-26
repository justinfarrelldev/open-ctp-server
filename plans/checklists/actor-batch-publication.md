# Actor batch publication

- [x] Replace the byte-comparing decode hint with an engine-owned normalized graph paired by the final encoder with its immutable indexed world. No deferred tile/slot encoders retained. Each consumer gets its own mutable read.
- [x] Publish only after commit, bounded by the existing 64 MiB world cap. Require the same publisher handle, game, durable locked token, schema, revision and event sequence. Keep cold restore admission and fresh locked rules pins; publication of lossy UTF-8 identities cannot skip cold admission.
- [x] Red/green differential tests: caller and consumer mutations, exact bytes, same-head fork, lossy identity collision (red: warm accepted a cold-rejected world), stale CAS rollback, same-head token change and cold restart on real PostgreSQL. Captured rev97 read: 59.8 ms / 25.9 MB including the owned read vs cold 1870 ms / 565 MB. Previous hint alone took 336 ms / 281 MB before the same owned read.
- [x] Run consecutive actors from the real rev97 dump. Baseline and typed path produce identical eight command kinds and canonical hashes at rev101 and rev105. One warm batch sample 20.31 s baseline / 12.94 s typed; not a whole-turn latency gate. Evidence: `.git/verification/huge-seven/typed-actor-pair` in main checkout.
- [ ] Evaluate the published human pass handoff independently.
- [ ] Parent integrated freeze, review and full gate.
