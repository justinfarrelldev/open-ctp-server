# Setup rejection diagnostics

- [x] Add tests proving setup handler refusals log at WARN with production/default logging, operation/status/reason, unchanged HTTP behavior and no query/session/body/database-secret leakage.
- [x] Add shared always-on setup error reporting across setup mutation/start handlers; no successful-request logging or debug-build dependency.
- [x] Review privacy and bounded output; targeted RED→GREEN and handler/setup regressions pass under race (1.328s), vet passes and normal production `go build .` passes. No request/session/query/header/body/raw backend detail logging; public quoted values redacted and reason bounded. Working freeze618 passes (0.977s).
- [x] Isolate this diagnostic change in an atomic normal-hook commit; preserve unrelated AI-parity work/index. Baseline537 manifest changes ONLY the game handler hash; working618 manifest remains separate.
