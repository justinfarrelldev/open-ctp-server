-- This populated game was backfilled by the scheduler-slot migration.
CREATE TABLE part_compression_baseline AS
SELECT p.section, p.member, p.ctid AS tuple_id, p.xmin::text AS creator,
       t.token, pg_relation_filenode(p.tableoid) AS file_id
FROM public.gameplay_state_parts p JOIN public.gameplay_world_tokens t USING (game_id)
WHERE p.game_id=9100;
