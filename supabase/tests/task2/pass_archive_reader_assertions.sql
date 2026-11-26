-- Stage a mixed manifest directly, so the reader is tested independently
-- of any archive-producing writer or migration backfill.
BEGIN;
DELETE FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn';
INSERT INTO public.gameplay_state_parts(game_id,section,member,manifest,payload) VALUES
 (9100,'native_source_turn','',true,'["header","slot:0","archive-slot:1","pass:1:m:0","pass:1:m:1","pass:1:h:0","slot:2"]'),
 (9100,'native_source_turn','header',false,'{"stage":"callback","events":{"selected_actor":"p"},"scheduler":{"meta":17}}'),
 (9100,'native_source_turn','slot:0',false,'null'),(9100,'native_source_turn','slot:2',false,'{}'),
 (9100,'native_source_turn','archive-slot:1',false,'[{"goals":[],"work":{}},-2,1]'),
 (9100,'native_source_turn','pass:1:m:0',false,'{"id":1}'),(9100,'native_source_turn','pass:1:m:1',false,'{"id":2}'),(9100,'native_source_turn','pass:1:h:0',false,'null');
DO $$ DECLARE got jsonb; BEGIN
 SELECT canonical_state_json#>'{native_source_turn,scheduler,slots}' INTO STRICT got FROM public.world_turn_states WHERE game_id=9100;
 IF got IS DISTINCT FROM '[null,{"goals":[],"work":{"matching_history":[{"id":1}],"matching":{"id":2},"human_sort_history":[null]}},{}]'::jsonb THEN RAISE EXCEPTION 'mixed manifest reconstruction: %',got;END IF;
 IF public.gameplay_read_scheduler_turn(9100,(SELECT payload FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member=''))#>'{scheduler,slots}' IS DISTINCT FROM got THEN RAISE EXCEPTION 'direct slot reader differs'; END IF;
 IF public.gameplay_discovery_turn(9100) IS DISTINCT FROM '{"native_source_turn":{"stage":"callback","events":{"selected_actor":"p"}}}'::jsonb THEN RAISE EXCEPTION 'mixed manifest not discoverable';END IF;
 UPDATE public.gameplay_state_parts SET payload=jsonb_set(payload,'{5}','"pass:1:m:1"') WHERE game_id=9100 AND section='native_source_turn' AND member='';
 BEGIN PERFORM public.gameplay_discovery_turn(9100); RAISE EXCEPTION 'discovery accepted duplicate pass key';EXCEPTION WHEN data_exception THEN NULL; END;
 UPDATE public.gameplay_state_parts SET payload=jsonb_set(payload,'{5}','"pass:1:h:0"') WHERE game_id=9100 AND section='native_source_turn' AND member='';
 UPDATE public.gameplay_state_parts SET payload='[{"work":{}},-1,2]' WHERE game_id=9100 AND section='native_source_turn' AND member='archive-slot:1';
 BEGIN PERFORM public.gameplay_read_state_parts(9100);RAISE EXCEPTION 'archive read reassigned a pass to the wrong family';EXCEPTION WHEN data_exception THEN NULL;END;
 UPDATE public.gameplay_state_parts SET payload='[{"work":{}},-2,1]' WHERE game_id=9100 AND section='native_source_turn' AND member='archive-slot:1';
 UPDATE public.gameplay_state_parts SET payload='null' WHERE game_id=9100 AND section='native_source_turn' AND member='pass:1:m:1';
 BEGIN PERFORM public.gameplay_read_state_parts(9100);RAISE EXCEPTION 'archive read accepted null current pass';EXCEPTION WHEN data_exception THEN NULL;END;
 DELETE FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='pass:1:m:1';
 BEGIN PERFORM public.gameplay_discovery_turn(9100); RAISE EXCEPTION 'discovery accepted missing pass';EXCEPTION WHEN data_exception THEN NULL; END;
 BEGIN PERFORM public.gameplay_read_state_parts(9100); RAISE EXCEPTION 'world accepted missing pass';EXCEPTION WHEN data_exception THEN NULL; END;
END $$;
ROLLBACK;
