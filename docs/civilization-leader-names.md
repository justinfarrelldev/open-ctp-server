# Civilization leader names (server requirement)

Leader names are **required server-owned civilization state**, independent of account names, AI account labels, and the game title. They are per game participant, persisted during setup, copied to the nation at startup, and retained across reloads.

## Setup API

Apply migration `20260811130000_civilization_leader_name.sql` before deploying the server.

An authenticated joined player sets their own name using the existing country-selection endpoint:

```json
POST /game/select_country
{"session_id":88,"game_id":44,"country":"Greeks","leader_name":"Queen Zoë"}
```

Country remains required; to edit only the name, resend the selected country. Existing country uniqueness, membership, transaction locking, and setup-only restrictions apply. A player cannot select another participant as the target. Do not use `/account/update` or rename the game for this purpose.

The owner can also supply `leader_name` to `/game/add_ai`, both when creating a managed AI and when converting an existing participant to AI control. `name` on that endpoint remains the separate account label.

- Omitted/null `leader_name`: leave the existing custom name unchanged.
- Empty/whitespace-only string: clear the custom override; startup uses the selected civilization's default.
- Otherwise: trim surrounding Unicode whitespace; accept at most 128 Unicode characters, valid UTF-8, no control characters. Invalid input returns 400 without writes.
- These operations are rejected once the game starts (409). No mid-game leader-rename command is introduced.
- Names need not be unique. Display them as text, never HTML.

`GET /game` and setup mutation responses return `players[].leader_name`, including an explicit empty string for the default. This is the **override**, not a client-generated fallback. A country change preserves an explicit custom name; clear it explicitly to choose the new civilization's default.

## Started-game identity

Current/resync gameplay projections return `players[].leader_name` alongside `id`, `nation_id`, `civilization_id`, and `color_index`. These are public participant identities for authorized viewers; they are not gated on discovering a unit. Never derive gameplay names from account display names.

The started nation stores the resolved name in canonical state. Retail defaults are imported from the civilization record and its English localized leader reference (e.g. Greeks → Alexander the Great, Romans → Julius Caesar). Since gender selection is not currently a setup API, the default is the record's male/default leader; the female reference is also preserved in the rules catalog. Custom names have no gender restriction.

Legacy saves with no leader name remain unchanged: the client may display a neutral placeholder, but must not write inferred account/title data back to the server.

## Source and verification

`CivilisationData.cpp::SetLeaderName` stores a civilization-specific override, and `ResetCiv`/`ResetGender` resolve the civilization's localized male/female default. The new server bounds and validates strings rather than reproducing the source's unchecked `strcpy`.

Tests cover human/custom and AI/default names, Unicode validation, SQL persistence and setup responses, omission/reset semantics, canonical reload, public projection after runtime reconstruction, and rejection after startup. See `internal/game/leader_name*_test.go` and `internal/e2e/onboarding/leader_name_test.go`.
