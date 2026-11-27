# Participant scheduler Sort publication

- [x] Red: replacement of a Sort checkpoint with identical metadata must not use prior wire; clean accepted receipt shares its encoding through both snapshot copies.
- [x] Green: seal checkpoint bytes at actual Sort writer / decoder. Reuse only complete small receipt header plus the same immutable checkpoint at the locked publication boundary. Unknown and oversized values stay cold.
- [ ] Refactor/review canonical bytes, codec error/empty semantics, and detached reads. Measure restored PG16 participant time, changed state-part rows and hashes against parent.

The family is **current BeginScheduler Sort receipts in archived scheduler slots**, not all slot state. The actual sort writer (CTP2 `ctpai.cpp:791`, `scheduler.cpp:550–574`) still computes priorities and rolls back agents. The Go writer seals the replacement checkpoint bytes. An ordinary owned copy shares only that immutable seal, not a mutable history or a slice from the caller. A changed callback/header, changed checkpoint (including a fresh equal decode), absence, or borrowed publication cannot claim a hit. Local and storage empty/null behavior remains distinct. The complete field map has a 4 MiB wire budget per frontier, not a process cache.

The sparse patch verifies the same private field token at the same key and compares the rest of the archive envelope including signed counts. SQL restores have no tokens. Other fields, validation, visibility, command execution, canonical world assembly, and copying the bytes into the SQL shell still cost work. There is no general no-scan/no-copy world claim.
