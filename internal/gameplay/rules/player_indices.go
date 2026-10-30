package rules

// OriginalPlayerIndexVersion assigns fresh political player slots, not colors
// or civilization DB ordinals. CTP2 gstypes.h/player.h reserve32 total slots;
// normal players occupy1..31 and the neutral barbarian identity occupies0.
const OriginalPlayerIndexVersion = "ctp2-source-player-indices-v1"
const OriginalMaxPlayers = 32
