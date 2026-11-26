DO $$ DECLARE old archive_upgrade_witness%ROWTYPE;prior tid;updated jsonb;expected jsonb;BEGIN
 SELECT * INTO STRICT old FROM archive_upgrade_witness;
 IF old.old_apply<>'public.gameplay_apply_state_parts(bigint,jsonb)'::regprocedure::oid OR old.old_split<>'public.gameplay_section_rows(text,jsonb)'::regprocedure::oid THEN RAISE EXCEPTION 'existing SQL dependencies still point to old writer'; END IF;
 IF (SELECT token FROM public.gameplay_world_tokens WHERE game_id=9100)=old.token OR (SELECT revision FROM public.world_turn_heads WHERE game_id=9100)<>old.rev OR (SELECT count(*) FROM public.gameplay_command_receipts WHERE game_id=9100)<>old.receipts OR old.doc IS DISTINCT FROM public.gameplay_read_sections(9100,ARRAY['native_source_turn']) THEN RAISE EXCEPTION 'backfill changed world or did not invalidate old token';END IF;
 IF old.untouched IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:0') OR old.header_tuple IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='header') THEN RAISE EXCEPTION 'backfill rewrote unaffected tuple';END IF;
 PERFORM public.gameplay_apply_archive_parts(9100,'{"set":[{"section":"native_source_turn","member":"slot:0","manifest":false,"payload":null}],"delete":[]}');
 IF old.untouched IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:0') THEN RAISE EXCEPTION 'unchanged null slot rewritten'; END IF;
 SELECT ctid INTO STRICT prior FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='pass:1:m:1';
 updated:='{"big":1,"work":{"matching_history":[{"id":1},{"id":2}],"matching":{"id":3},"human_sort_history":[{"id":4}]}}';expected:=jsonb_set(old.doc,'{native_source_turn,scheduler,slots,1}',updated);
 -- A still-running old binary emits a flat slot delta: apply it logically,
 -- never insert an orphan that the new ordered manifest would ignore.
 PERFORM public.gameplay_apply_state_parts(9100,jsonb_build_object('delete','[]'::jsonb,'set',jsonb_build_array(jsonb_build_object('section','native_source_turn','member','slot:1','manifest',false,'payload',updated))));
 IF public.gameplay_read_sections(9100,ARRAY['native_source_turn']) IS DISTINCT FROM expected OR prior IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='pass:1:m:1') OR EXISTS(SELECT FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:1') THEN RAISE EXCEPTION 'old writer lost change or rewrote archived pass';END IF;
 -- Restore original fixture through the ordinary full writer. Removed pass
 -- keys must be physically absent, not just unreachable via the manifest.
 PERFORM public.gameplay_replace_sections(9100,expected,jsonb_set(old.doc,'{native_source_turn,scheduler,slots,1}','{"big":1}'));
 IF EXISTS(SELECT FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND (member LIKE 'archive-slot:%' OR member LIKE 'pass:%')) THEN RAISE EXCEPTION 'orphaned history';END IF;
END $$;
DROP TABLE archive_upgrade_witness;
