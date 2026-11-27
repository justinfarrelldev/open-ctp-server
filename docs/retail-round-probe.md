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

## Compatibility trials on the two local installations

Each row used the same offline probe, separate scratch copy and fresh prefix. To reproduce a variant, edit **a temporary copy of the probe**, at the launch line inside its `PROBE` block; host environment overrides do not pass through `--clearenv`. No game binary was patched.

| Installation / change | Verified endpoint |
|---|---|
| Client, `taskset -c 0 tools/retail-round-probe.sh "$CTPCLIENT/ctp2"` (CPU 0 in host's allowed mask; shipped `gog_ctp2.sdb` names `SingleProcAffinity`) | `Program Error`; read fault at `52460000`. CPU affinity alone did not restore play. |
| Client, `wine ctp2.exe -nointromovie` | Same `0A33371C` read at `7BC2743F`. `nointromovie` is a shipped startup option (`ctp/civ3_main.cpp`); the intro is not the only blocker. |
| Client, set `winecfg -v win98` before that launch | Same fault. |
| Client, `WINEDLLOVERRIDES=winmm,wsock32,mswsock=b wine ctp2.exe` | Same fault using Wine's builtin multimedia and socket DLLs. |
| Server's `ctp2/ctp2_released_game`, unmodified probe | Same PE hash, **different data**. Game-owned `Const.txt line 193: Error` dialog, not a playable window. No edits to rules to force progress. |

For the client, substituting `winedbg ctp2.exe` for `wine ctp2.exe` and issuing `cont`, then `bt` on fault showed the retail caller `ctp2+0x2301` → `msvcrt!free` → `ntdll!RtlFreeHeap` → fault in `block_get_subheap`. A separate `WINEDEBUG=fixme-all,+file` launch showed opens of `english/gamedata/cut_str.txt`, `default/gamedata/sounds.txt`, then a write-open of the scratch `userprofile.txt` before the fault. These observations locate the failure during startup; they do **not** identify the original bad allocation or prove any file is corrupt. No retail End Turn input was possible. The server copy's `Const.txt` SHA-256 is `8d3f956c363f8eb69c2cd22cb122059bad7f53e59751a1d96822db055f5bc050`; the client copy's is `5d0de6ba97d1c4fbd2d6365aaa12e6c12910019ce6e37c644ece9ffeb82ff56a`. Do not treat the server copy as a clean second distribution. To check the dialog regression on the known mixed fixture:

```sh
CTP2_MIXED_INSTALL="$CTPSERVER/ctp2/ctp2_released_game" tools/retail-round-probe-test.sh
```

### Source-port alternative (not retail)

A locally built Linux x86-64 `~/Projects/ctp2_root/ctp2_gog/ctp2_program/ctp/ctp2` (ELF SHA-256 `c1dae34c7ed73a5fe5d3fd8d4bc48981d36b3265a28c312b94dd1c7e21085b91`, same hash as the `~/Projects/ctp2_root/ctp2_ae/ctp2_code/ctp/ctp2` build) **accepted a New Game click**. In the same copied-tree/private Xvfb sandbox, using this paired `ctp2_gog` data tree, skip Wine setup, start `SDL_AUDIODRIVER=dummy ./ctp2 -nointromovie` in `game/ctp2_program/ctp`. At 1024×768 the main screen read **Apolyton Edition 2025-04-13**. A left click at (800,398) after startup changed the captured frame to New Game: Romans / Julius Caesar, Prince, Earth World, 5 empires, Regular. This is an interactive alternative for a **separately labeled port experiment**, not a verified Huge game or a retail clock. No port round was timed. The port's README and `LICENSE.md` describe published source subject to Activision's limited-use EULA, **not free software**; licensed local game data is still required. Neither binary nor game assets are distributed with this probe.

Next retail test: a verified matching installation on an isolated, compatible Windows runtime, then verify both control boundaries below. Do not substitute a source-port or server result.

## What would qualify on a working isolated runtime

- Use single-player, verify the largest map **and dimensions** (`Const.txt`: `MAP_SIZE_GIGANTIC 70 140 2`), difficulty, world shape, and eight regular civilizations: one human and seven active AI. Record barbarian activity separately. Do not assume `NumPlayers=8`: released source `ui/interface/spnewgamewindow.cpp` displays `GetNPlayers() - 1`. Verify actual roster and controllers in-game, not just requested settings.
- Create a fresh disposable pre-End-Turn save; record its hash, turn/date, roster, city/unit counts, settings and binary/data versions. Reload that save for repeated identical starts; successive rounds are a different series. Do not claim that a random map or the same numeric seed recreates the server's world or RNG history.
- From a quiescent human turn, timestamp the single accepted End Turn input on a monotonic clock. Stop only on the **next round/date for the same human with control restored**; verify from timestamped frames and a harmless UI response. Original `gs/utility/TurnCnt.cpp:BeginNewTurn` queues `GEV_BeginTurn` per player: one transition is not a full round. Record sampling interval and endpoint uncertainty. Discard rejected commands, unverified transitions and rounds interrupted by required human decisions; disclose exclusions.
- Record presentation settings (enemy moves, unit/combat animations, messages, autosave), rendering mode, host load and Wine/Xvfb versions. Time only that control-to-control interval, not loading, map generation, menus, idle human time or dialog dismissal. It **includes** any intervening rendering, animations and upkeep; don't call it pure AI CPU time or subtract guessed animation durations. Compare animation-on/off only as separately labeled paired runs. Report raw samples, repetitions and median for each save/turn, distinguish cold vs warm.
- Compare only like boundaries. A server planner microbenchmark, SQL commit, or snapshot-delivery measurement does not equal retail's visible round. Even two full-round wall clocks differ in controller implementations, world state, rendering, host/runtime and persistence. Without matched fixtures label them contextual observations, not parity or speedup proof.
