# Retail game setup: client integration

These settings are server-authoritative, setup-only, and pinned at game start.
Use the existing authenticated endpoints; no client-side simulation, invented
starting discoveries, or account/game-title substitution is required.

## Write and read setup

The owner sets rule options through `POST /game/update_rules`:

```json
{
  "game_id": 42,
  "rules_json": [
    "difficulty:medium", "start-age:AGE_ONE",
    "barbarian-risk:boring-hordes", "bloodlust:off", "pollution:on",
    "map-wet-dry:5", "map-warm-cold:5", "map-ocean-land:3",
    "map-island-continent:5", "map-homogeneous-diverse:8", "map-trade-goods:5"
  ]
}
```

`rules_json` is an array, not a JSON-encoded string. Send the complete desired
array: updates replace it. Preserve unrelated options when editing a single knob.
`PUT /game/update_game` also accepts it under `game.rules_json`. Use existing
session authentication. Unauthorized, locked, started, or otherwise invalid setup
updates fail without a partial write. Duplicate/malformed/unknown retail knobs
return 400; synthetic rules mode rejects retail settings rather than ignoring them.

`POST /game/update_style` accepts the existing `style`, `map_size`, `climate`,
`wetness`, and `map_shape` fields. Existing world-shape behavior is unchanged.
`starting_settlers` is 1..12, set at creation or through
`POST /game/update_starting_settlers`; it is not a rules-array option.

Read setup with `GET /game/get_game` (the existing `game.rules_json` response is
a JSON-encoded string; decode it to edit the options array). After start, use the viewer-authorized
`rules.setup` projection for difficulty/effects, risk, Bloodlust, pollution and
single-/multihuman policy; `rules.starting_difficulty` and `rules.start_age_id`
remain available. Do not infer current rules from local profile files or assume
old saves gained these policies. Absence of a policy is meaningful.

## Defaults and controls

| Option | Values | Default |
| --- | --- | --- |
| `difficulty` | `beginner`, `easy`, `medium`, `hard`, `very-hard`, `impossible` | `medium` |
| `start-age` | pinned age IDs within the ending-age interval | first age (`AGE_ONE`) |
| `barbarian-risk` | `villages-only`, `boring-hordes`, `decent-hordes`, `raging-hordes` | `boring-hordes` |
| `bloodlust` | `on`, `off` | `off` |
| `pollution` | `on`, `off` | `on` |

Map sliders are integers **0..10**, using original integer interpolation, not
arbitrary percentages:

| Option | 0 → 10 | Default |
| --- | --- | --- |
| `map-wet-dry` | wet → dry | 5 |
| `map-warm-cold` | warm → cold | 5 |
| `map-ocean-land` | 10% → 100% target land | 3 (37%) |
| `map-island-continent` | islands → continents | 5 |
| `map-homogeneous-diverse` | low → high plasma roughness/diversity | 8 |
| `map-trade-goods` | 25 → 75 original richness parameter | 5 (50) |

Richness controls a jittered placement grid; it is not the percentage of occupied
tiles. Land is a histogram target, not a guarantee after coastal cleanup.
If explicit wet/dry is omitted, legacy `wetness` maps to `(100-wetness)/10`.
If explicit warm/cold is omitted, `cold` maps to 10, `tropical`/`arid` to 0,
and other climates to 5. Explicit slider options take precedence.

New retail maps use `ctp2-setup-settings-v5` and these actual ConstDB dimensions:

| Size | Width × height |
| --- | --- |
| `small` | 26 × 52 |
| `medium` | 48 × 96 |
| `large` | 64 × 128 |
| `huge` | 70 × 140 |
| `duel` (server extension) | 20 × 40 |

Do not use `map.txt`'s small preset dimensions (24×48) as generated dimensions.
Plugin presets use nearest-area lookup, separately from world allocation.
Older generator versions keep their saved dimensions and behavior.

## Applied gameplay behavior

- **Difficulty:** source-ordered starting discoveries/caps, human starting gold
  100, AI gold/public works, research handicap and human science bonus, AI research,
  production and gross-gold-income adjustments, contentment/riot chance, and the
  selected pollution profile. AI adjustments use age band 0 because the original
  executable call sites do so. New imports preserve DiffDB's unusual ahead-branch
  direction/discontinuities; they are not replaced with a smoother balance curve.
  Saved yearly strength inputs include knowledge cost, armed-unit shield cost/2,
  building/wonder costs, net city production and gross gold income. Snapshots
  follow the server's existing whole-round economy pipeline rather than changing
  its turn-policy model to native per-player economic processing.
- **Starting units:** one-human games use original singleplayer difficulty and
  location-score compensation when `starting_settlers` is the default 1.
  Multihuman games and explicit non-default counts retain the requested count.
  Starting gold is not copied into public works.
- **Bloodlust:** disables Gaia, including Controller construction and countdown;
  it does **not** mean conquest-only. Score/diplomacy remain unless explicitly
  changed with existing `victory:*` options. Conflicting Bloodlust/Gaia selections
  fail. Multihuman sessions disable Gaia as original network games do; one human
  plus AI models retail singleplayer. A multihuman Gaia-only setup is rejected.
- **Pollution off:** suppresses city emissions/unhappiness and global pollution
  history/disasters. Nuclear damage and nuclear pollution remain, as in source.
- **Barbarians:** original yearly probabilities are 0%, 4%, 6%, 10%, not the later
  modified bundled risks. The Vandals are a dedicated **hostile AI civilization**,
  always at war, not a diplomatically neutral empire. They use ordinary persisted
  AI authority/receipts, do not consume an empire slot or win empire victories,
  and cannot negotiate peace. The faction starts with original AI initial
  discoveries/gold/public works, explored terrain, anarchy/war strategy and zero
  science/public-works allocations. It joins turn scheduling when units appear.
  Original round 20 is engine turn 21; births stop at original round 350. As in
  `BeginYear`, the annual chance draw continues after the birth cutoff.
- **RNG:** new retail games use the original subtractive generator and a shared
  saved gameplay stream. A draw for one action can affect a later barbarian draw.
  Hut outcomes are rolled at creation, not when a player opens a hut. Seeds,
  buffers, future hut outcomes and hidden faction knowledge are never client data.

## Civilization leaders

Use optional `leader_name` on `POST /game/select_country` for the caller and
`POST /game/add_ai` for an owner-added AI. Omission/null preserves an override;
empty clears it. Started participant identities include `players[].leader_name`
and `is_barbarian`. See [leader-name integration](civilization-leader-names.md)
for validation, fallback, authorization, and restart behavior. Treat barbarians as
a distinct faction in rendering, not a normal palette slot or lobby participant.

## Compatibility and scope

The original scalar geometric/crater/plasma2 algorithms, slider interpolation,
histograms, goods grid and risk data are source-backed; independent compiled C++
oracles verify the ports and RNG. Geometric rectangle-coordinate and signed-byte
normalization defects are fixed rather than reproduced. Searches and allocations
are bounded; the single-human barbarian visibility bug is fixed.

This is not Windows binary save/seed compatibility. The existing server topology,
river and spawn-placement systems remain in use; maps are not promised to be
identical to the native executable. Runtime/policy versions preserve older pins,
including their earlier RNG/AI-adjustment policies. Original SLIC scripts are not
executed. Imported human-food/distance coefficients are zero in the original six
profiles; big-city display/legacy fields are preserved rather than advertised as
new active mechanics. Later-age calendar epoch behavior is unchanged.

Source review and verification checklist:
`plans/checklists/retail-setup-settings.md`.
