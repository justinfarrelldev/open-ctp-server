-- Earth/donut are wrapping modes, not geographic presets. Existing canonical
-- gameplay saves without topology remain bounded; never reinterpret old saves.
ALTER TABLE games ADD COLUMN map_shape text NOT NULL DEFAULT 'earth'
    CHECK (map_shape IN ('earth', 'donut', 'flat'));
-- Setup games can adopt the new default; started legacy games cannot.
UPDATE games SET map_shape = 'flat' WHERE status <> 'setup';
ALTER TABLE world_snapshots ADD COLUMN map_shape text NOT NULL DEFAULT ''
    CHECK (map_shape IN ('', 'earth', 'donut', 'flat'));
