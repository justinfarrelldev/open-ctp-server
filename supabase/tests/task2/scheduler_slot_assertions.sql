BEGIN;
DO $$ DECLARE before jsonb := '{"stage":"ready","scheduler":{"meta":17,"slots":[null,{"big":1}]}}'; unchanged tid; orig uuid; BEGIN
 SELECT ctid INTO STRICT unchanged FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:0';
 SELECT token INTO STRICT orig FROM public.gameplay_world_tokens WHERE game_id=9100;
 IF (SELECT canonical_state_json->'native_source_turn' FROM public.gameplay_scheduling_sections WHERE game_id=9100) IS DISTINCT FROM before THEN RAISE EXCEPTION 'scheduler projection lost fields'; END IF;
 IF (SELECT canonical_state_json #> '{native_source_turn}' FROM public.gameplay_ai_discovery_sections WHERE game_id=9100) IS DISTINCT FROM '{"stage":"ready","events":{"selected_actor":null}}'::jsonb THEN RAISE EXCEPTION 'AI poll did not project the source frontier'; END IF;
 UPDATE public.gameplay_state_parts SET payload='{"big":2}' WHERE game_id=9100 AND section='native_source_turn' AND member='slot:1';
 IF (SELECT canonical_state_json->'native_source_turn' FROM public.world_turn_states WHERE game_id=9100) IS DISTINCT FROM jsonb_set(before,'{scheduler,slots,1,big}','2') OR unchanged IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:0') OR orig=(SELECT token FROM public.gameplay_world_tokens WHERE game_id=9100) THEN RAISE EXCEPTION 'external slot write lost, invalidation missing or unrelated tuple changed'; END IF;
 DELETE FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:1';
 BEGIN PERFORM canonical_state_json FROM public.gameplay_ai_discovery_sections WHERE game_id=9100;RAISE EXCEPTION 'discovery accepted missing slot'; EXCEPTION WHEN data_exception THEN NULL; END;
 DELETE FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='header';
 BEGIN PERFORM public.gameplay_read_state_parts(9100);RAISE EXCEPTION 'missing header accepted'; EXCEPTION WHEN data_exception THEN NULL; END;
END $$;
ROLLBACK;

-- After rollback every slot, header, token and revision is back. Remove the
-- fixture for unrelated tests via the ordinary SQL section replacement path.
DO $$ DECLARE old jsonb; BEGIN
 SELECT public.gameplay_read_sections(9100,ARRAY['native_source_turn']) INTO old;
 IF old IS DISTINCT FROM '{"native_source_turn":{"stage":"ready","scheduler":{"meta":17,"slots":[null,{"big":1}]}}}'::jsonb THEN RAISE EXCEPTION 'scheduler rollback lost changes'; END IF;
 PERFORM public.gameplay_replace_sections(9100,old,'{}');
 IF public.gameplay_discovery_turn(9100) <> '{}'::jsonb THEN RAISE EXCEPTION 'absent source turn invented by discovery'; END IF;
 PERFORM public.gameplay_replace_sections(9100,'{}','{"native_source_turn":{"stage":"source-dispatch","events":{"selected_actor":"test"}}}');
 IF public.gameplay_discovery_turn(9100) IS DISTINCT FROM '{"native_source_turn":{"stage":"source-dispatch","events":{"selected_actor":"test"}}}'::jsonb THEN RAISE EXCEPTION 'scalar source discovery lost fields'; END IF;
 PERFORM public.gameplay_replace_sections(9100,public.gameplay_read_sections(9100,ARRAY['native_source_turn']),'{}');
 IF EXISTS(SELECT FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn') THEN RAISE EXCEPTION 'deletion left scheduler members'; END IF;
END $$;
