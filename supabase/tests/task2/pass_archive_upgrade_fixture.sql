-- A real legacy slot before physical migration. The unrelated slot and
-- header must keep their tuple identities; changing storage invalidates the
-- prior world token without changing the logical revision or receipt rows.
UPDATE public.gameplay_state_parts SET payload='{"big":1,"work":{"matching_history":[{"id":1}],"matching":{"id":2},"human_sort":{"id":4}}}' WHERE game_id=9100 AND section='native_source_turn' AND member='slot:1';
CREATE TABLE archive_upgrade_witness AS SELECT
 'public.gameplay_apply_state_parts(bigint,jsonb)'::regprocedure::oid old_apply,
 'public.gameplay_section_rows(text,jsonb)'::regprocedure::oid old_split,
 (SELECT token FROM public.gameplay_world_tokens WHERE game_id=9100) token,
 (SELECT revision FROM public.world_turn_heads WHERE game_id=9100) rev,
 (SELECT count(*) FROM public.gameplay_command_receipts WHERE game_id=9100) receipts,
 (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:0') untouched,
 (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='header') header_tuple,
 public.gameplay_read_sections(9100,ARRAY['native_source_turn']) doc;
