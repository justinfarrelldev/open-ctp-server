package rules

// OriginalDiplomaticCommandsVersion selects shared human/AI negotiation bodies;
// omission preserves legacy Treaty/proposal semantics and never grants a default.
const OriginalDiplomaticCommandsVersion = "ctp2-source-diplomatic-commands-v1"

// Explicit shared server adaptation: active source promises are FIFO, never
// silently superseded/pruned. Further real activation rejects atomically.
const OriginalDiplomaticActiveThreatCapacity = 128
