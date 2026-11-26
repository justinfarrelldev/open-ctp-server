# Original CTP II Huge / seven-AI round timing: blocked at startup

**Zero verified rounds; no retail latency estimate or retail/server speed ratio.** The supplied `ctp2_program/ctp/ctp2.exe` is PE32/i386, SHA-256 `c688b92a4cee826702c27dfa5b4211ff58d3bc194e668f80f4239825152943e6`. It matches the executable under the parent project's `ctp2/ctp2_released_game` by hash. This identifies the binary, not the provenance of every installed DLL or data file.

## Reproduce the observation, not a benchmark

On this x86-64 WSL2 host (Debian Wine 8.0~repack-4 including i386, Xvfb 21.1.7), from repository root:

```sh
tools/retail-round-probe-test.sh
tools/retail-round-probe.sh /home/justi/Projects/ctp-client/ctp2
```

Use only a local, lawfully available installation. The script requires Debian's merged `/usr` layout, `bwrap` with namespaces, `wineboot`, Xvfb and X11 query tools. It extracts game files into a private temporary directory, excludes saves and profiles, checks for nonregular files, then runs Wine with a new win32 prefix and private Xvfb in network/PID/mount isolation. The real home, install, desktop, devices and server sockets are not mounted. Registry paths follow `installscript.vdf` and point into the copy. No installer download, media emulation or changes to license checks. Scratch is removed on normal exit, including the observed error exit. There is no fallback to a host display or default Wine prefix.

With a 1024×768×24 framebuffer, `xwininfo` showed a `CTP II` window **and** `Program Error` from `winedbg.exe`; the game log reported `Unhandled page fault on read access to 0A33371C at address 7BC2743F`. Retried with null audio output instead of a missing sound card and separately a 16-bit framebuffer; same fault. The script reproduces the null-output, 24-bit variant (exit 2 on this fault). A window, live process, or the probe's 15-second observation delay is **not** evidence of a menu, live game, or completed AI turn. No actionable menu, new-game settings, seed, or human-control return verified. Cause undetermined; no evidence establishes a licensing failure. Stop rather than weaken isolation or work around protection.

## What would qualify on a working isolated runtime

- Use single-player, verify the largest map **and dimensions** (`Const.txt`: `MAP_SIZE_GIGANTIC 70 140 2`), difficulty, world shape, and eight regular civilizations: one human and seven active AI. Record barbarian activity separately. Do not assume `NumPlayers=8`: released source `ui/interface/spnewgamewindow.cpp` displays `GetNPlayers() - 1`. Verify actual roster and controllers in-game, not just requested settings.
- Create a fresh disposable pre-End-Turn save; record its hash, turn/date, roster, city/unit counts, settings and binary/data versions. Reload that save for repeated identical starts; successive rounds are a different series. Do not claim that a random map or the same numeric seed recreates the server's world or RNG history.
- From a quiescent human turn, timestamp the single accepted End Turn input on a monotonic clock. Stop only on the **next round/date for the same human with control restored**; verify from timestamped frames and a harmless UI response. Original `gs/utility/TurnCnt.cpp:BeginNewTurn` queues `GEV_BeginTurn` per player: one transition is not a full round. Record sampling interval and endpoint uncertainty. Discard rejected commands, unverified transitions and rounds interrupted by required human decisions; disclose exclusions.
- Record presentation settings (enemy moves, unit/combat animations, messages, autosave), rendering mode, host load and Wine/Xvfb versions. Time only that control-to-control interval, not loading, map generation, menus, idle human time or dialog dismissal. It **includes** any intervening rendering, animations and upkeep; don't call it pure AI CPU time or subtract guessed animation durations. Compare animation-on/off only as separately labeled paired runs. Report raw samples, repetitions and median for each save/turn, distinguish cold vs warm.
- Compare only like boundaries. A server planner microbenchmark, SQL commit, or snapshot-delivery measurement does not equal retail's visible round. Even two full-round wall clocks differ in controller implementations, world state, rendering, host/runtime and persistence. Without matched fixtures label them contextual observations, not parity or speedup proof.
