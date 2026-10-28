# Selected installation and independent-reference investigation

## A distinct original-schema installation is available

The server's `ctp2/ctp2_released_game` aidata is still the modified Apolyton cohort described in DATA-001. A separate installation was found at `$CTPCLIENT/ctp2` (the client repository's game assets). **The previous blanket statement that no other installation data was available was incomplete.** No client code or installed asset was changed during this investigation.

Read-only admission succeeds:

```sh
go run ./cmd/import-ai \
  --game-data-dir "$CTPCLIENT/ctp2/ctp2_data/default/gamedata" \
  --ai-data-dir "$CTPCLIENT/ctp2/ctp2_data/default/aidata"
```

- Schema: `ctp2-2003-ai-schema-v1`
- Schema SHA-256: `aa87012ae0fd0d617a843b89dfe033cb0c588317b23cb381c8eaa0e4b86458db`
- Catalog hash: `748534a8a5056043782e1795ddbd4ec55b86b590c5aebaab939aaf1d4e921142`
- 12 files, **173 actual records**: 40 goals, 28 strategies, 10 personalities and the associated lists/diplomacy records. Old `# 35`/`# 24`/`# 8` comments are not actual record counts.
- Strategies file: 105,592 bytes, SHA-256 `bd9bdac67d37692a8de04fa670f2a3081825d88d2230158a04f2c7e95cdcf0c0`.

The new explicit opt-in Go test pins all twelve byte digests/counts, reconstructs the canonical program, resolves every strategy/diplomacy record and checks literal selected-data defaults: science60, public works30, readiness2, distance modifier-50, settlement distance4/score600 and defense priority557000 with per-city eval/exec2/1. This test was **already green** against the existing admission/composition APIs, not a manufactured runtime RED.

```sh
CTP_ORIGINAL_AI_INSTALLATION="$CTPCLIENT/ctp2" \
  go test ./internal/gameplay/rules -run '^TestOriginalAISelectedInstallationCohort$' -count=1
```

Ordinary CI skips only this external-installation test when the explicit variable is absent. All synthetic/source fixtures remain unconditional. No game data is copied into repository fixtures, no live save is modified and no installation is selected silently.

## Provenance is still an evidence boundary

The installation has a retail 1.1 readme dated December 1, 2000 and a Steam-style signed installscript. Its PE32 executable has a December 8, 2000 linker timestamp, no symbols and SHA-256 `c688b92a4cee826702c27dfa5b4211ff58d3bc194e668f80f4239825152943e6`. The public SteamDB depot lists the matching-sized default aidata path: <https://steamdb.info/depot/572051/>. These corroborate a retail-family candidate, but a file size, old timestamp, signed installer-script block or locally computed hash is **not a vendor manifest authenticating all supplied bytes**. No public matching executable digest was found. The client installation also includes modern compatibility wrappers; that fact must not be hidden.

The full original-data authentication/decision-parity checkbox therefore remains open. Source-byte pins identify this selected cohort and prevent unnoticed drift; they do not certify every historical vanilla distribution or all gameplay coefficients.

## Original binary probe — not a trace oracle yet

Wine 8.0, Xvfb and bubblewrap are present. Go-only diagnostics copied executable/runtime files and a profile into a private temporary staging directory, then ran the original binary with the installation and host filesystem read-only, no network, isolated PID namespace/runtime directory and a disposable Wine prefix. Original saves were not loaded or copied; native changes could only affect the temporary copy. Temporary profile changes disabled intro/fullscreen movie/blitter/pop-cheat settings for this diagnostic only.

The executable reached an original progress window and remained at the first loading stage. Pure-Go X11 focus injection succeeded but did not resolve it. A Go1.23 Windows helper was unusable under this Wine because `bcryptprimitives.dll` was missing; that is a helper/environment incompatibility, not an original AI defect. The process was terminated at the diagnostic deadline and the namespace killed its descendants. This produced **no accepted gameplay, AI decision or turn trace**. Rendering a window is not independent policy validation.

Source `GameEventManager::Log` is `_DEBUG`-guarded, so merely passing `eventlog` to a stripped retail executable is not proof of available action logging. A real independent runner still needs successful startup, deterministic fixture loading/control and validated state/action extraction. No new C++ oracle was added, no original executable/source was patched and no gameplay parity checkbox was checked from this probe.

Temporary evidence: `/tmp/ctp-retail-ai-client-import.stdout`, `/tmp/ctp-retail-ai-selected-installation.log`, `/tmp/ctp-retail-native-probe.log`. These paths are session evidence, not a portable fixture archive or CI oracle.
