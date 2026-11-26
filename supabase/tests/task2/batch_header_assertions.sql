-- Keep the normal one-step guard even with complete evidence. Batch admission
-- must join the header to every receipt and its ordered events/outbox edges.
BEGIN;
DO $$ DECLARE
 base bigint; seq bigint; updates bigint; tile_before tid; complete_patch record;
BEGIN
 SELECT revision,last_event_sequence INTO STRICT base,seq FROM public.world_turn_heads WHERE game_id=9100;
 INSERT INTO public.gameplay_command_receipts(game_id,actor_player_id,idempotency_key,payload_sha256,result_json,resulting_revision,resulting_event_sequence)
 SELECT 9100,9102,'batch-'||i,repeat('a',64),'{}',base+i,seq+least(i,2) FROM generate_series(1,3) i;
 INSERT INTO public.gameplay_events(game_id,sequence,revision,ordinal,event_type,event_id,payload_json)
 SELECT 9100,seq+i,base+i,0,'batch','batch-'||i,'{}' FROM generate_series(1,2) i;
 INSERT INTO public.gameplay_event_outbox(game_id,sequence) VALUES (9100,seq+1),(9100,seq+2);
 BEGIN
  UPDATE public.world_turn_heads SET revision=base+3,last_event_sequence=seq+2 WHERE game_id=9100;
  RAISE EXCEPTION 'ordinary jump accepted';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM <> 'v1 gameplay revision must advance exactly one' THEN RAISE; END IF; END;
 FOR i IN 1..7 LOOP
  BEGIN
   CASE i
    WHEN 1 THEN DELETE FROM public.gameplay_event_outbox WHERE game_id=9100 AND sequence=seq+1;
    WHEN 2 THEN DELETE FROM public.gameplay_command_receipts WHERE game_id=9100 AND resulting_revision=base+2;
    WHEN 3 THEN UPDATE public.gameplay_events SET ordinal=2 WHERE game_id=9100 AND sequence=seq+1;
    WHEN 4 THEN UPDATE public.gameplay_command_receipts SET resulting_event_sequence=seq WHERE game_id=9100 AND resulting_revision=base+2;
    WHEN 5 THEN UPDATE public.gameplay_events SET revision=base+3 WHERE game_id=9100 AND sequence=seq+1;
    WHEN 6 THEN DELETE FROM public.gameplay_events WHERE game_id=9100 AND sequence=seq+1;
    WHEN 7 THEN INSERT INTO public.gameplay_command_receipts(game_id,actor_player_id,idempotency_key,payload_sha256,result_json,resulting_revision,resulting_event_sequence)
     VALUES (9100,9102,'duplicate-revision',repeat('a',64),'{}',base+1,seq+1);
   END CASE;
   UPDATE public.world_turn_heads SET batch_base_revision=base,revision=base+3,last_event_sequence=seq+2 WHERE game_id=9100;
   RAISE EXCEPTION 'bad batch % accepted',i;
  EXCEPTION WHEN check_violation THEN NULL; END;
 END LOOP;
 BEGIN
  UPDATE public.world_turn_heads SET batch_base_revision=base+1,revision=base+3,last_event_sequence=seq+2 WHERE game_id=9100;
  RAISE EXCEPTION 'stale explicit predecessor accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
 SELECT n_tup_upd INTO updates FROM pg_stat_xact_user_tables WHERE relid='public.world_turn_heads'::regclass;
 SELECT ctid INTO STRICT tile_before FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:a';
 WITH advanced AS (
  UPDATE public.world_turn_heads SET batch_base_revision=base,revision=base+3,last_event_sequence=seq+2,updated_at=now()
  WHERE game_id=9100 AND state_schema_version=1 AND revision=base AND last_event_sequence=seq RETURNING game_id
 ) SELECT public.gameplay_apply_state_parts(game_id,'{"set":[{"section":"phase","member":"","manifest":false,"payload":"turn"}],"delete":[]}')
 FROM advanced INTO STRICT complete_patch;
 IF (SELECT canonical_state_json->>'phase' FROM public.world_turn_states WHERE game_id=9100) IS DISTINCT FROM 'turn' OR
    tile_before IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:a') OR
    NOT EXISTS(SELECT FROM public.world_turn_heads WHERE game_id=9100 AND revision=base+3 AND batch_base_revision IS NULL) OR
    (SELECT n_tup_upd-updates FROM pg_stat_xact_user_tables WHERE relid='public.world_turn_heads'::regclass)<>1 THEN RAISE EXCEPTION 'three command batch did not write exactly one header'; END IF;
 RAISE NOTICE 'three consecutive commands (two events): one physical header update';
END $$;
ROLLBACK;
