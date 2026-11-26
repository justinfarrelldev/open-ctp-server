-- The disposable harness creates service_role without Supabase's BYPASSRLS.
BEGIN;
ALTER ROLE service_role BYPASSRLS;
SET LOCAL ROLE service_role;
SELECT token FROM public.gameplay_world_tokens WHERE game_id=9100 FOR UPDATE;
ROLLBACK;

-- Run after sparse_command_assertions installed a two-tile world.
BEGIN;
DO $$ DECLARE orig uuid; edited uuid; rev bigint; tile_tid tid; BEGIN
 SELECT revision INTO STRICT rev FROM public.world_turn_heads WHERE game_id=9100;
 SELECT token INTO STRICT orig FROM public.gameplay_world_tokens WHERE game_id=9100 FOR UPDATE;
 SELECT ctid INTO STRICT tile_tid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:a';
 UPDATE public.gameplay_state_parts SET payload='{"id":"other","tile":"a"}' WHERE game_id=9100 AND section='units' AND member='id:other';
 SELECT token INTO STRICT edited FROM public.gameplay_world_tokens WHERE game_id=9100;
 IF edited=orig OR rev<>(SELECT revision FROM public.world_turn_heads WHERE game_id=9100) OR tile_tid<>(SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:a') THEN RAISE EXCEPTION 'same-revision edit not isolated/invalidation missing'; END IF;
 DELETE FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:b';
 IF edited=(SELECT token FROM public.gameplay_world_tokens WHERE game_id=9100) THEN RAISE EXCEPTION 'missing member did not invalidate published world'; END IF;
 BEGIN
  PERFORM public.gameplay_read_state_parts(9100);
  RAISE EXCEPTION 'incomplete cold world read';
 EXCEPTION WHEN data_exception THEN NULL;
 END;
END $$;
ROLLBACK;

-- Reusing the same game ID and revision cannot revive its old cache entry.
BEGIN;
DO $$ DECLARE old_head public.world_turn_heads; orig uuid; BEGIN
 SELECT * INTO STRICT old_head FROM public.world_turn_heads WHERE game_id=9100;
 SELECT token INTO STRICT orig FROM public.gameplay_world_tokens WHERE game_id=9100;
 DELETE FROM public.world_turn_heads WHERE game_id=9100;
 INSERT INTO public.world_turn_heads SELECT old_head.*;
 IF NOT EXISTS(SELECT FROM public.gameplay_world_tokens WHERE game_id=9100 AND token<>orig) THEN RAISE EXCEPTION 'recreated world reused token'; END IF;
END $$;
ROLLBACK;

-- Measure physical parts access in this backend/transaction (not timing).
BEGIN;
UPDATE public.world_turn_states SET revision=revision+1,canonical_state_json=jsonb_set(canonical_state_json,'{tiles}',(
 SELECT jsonb_agg(jsonb_build_object('id',n::text,'terrain','grass') ORDER BY n DESC) FROM generate_series(1,9800) n
)) WHERE game_id=9100;
DO $$ DECLARE before_reads bigint; warm_reads bigint; cold_reads bigint; terrain jsonb; BEGIN
 SELECT seq_tup_read+idx_tup_fetch INTO STRICT before_reads FROM pg_stat_xact_user_tables WHERE relid='public.gameplay_state_parts'::regclass;
 PERFORM token::text FROM public.gameplay_world_tokens WHERE game_id=9100 FOR UPDATE;
 PERFORM h.state_schema_version,h.revision,h.last_event_sequence,s.ruleset_canonical_json::text,s.ruleset_content_hash,s.ruleset_version FROM public.world_turn_heads h JOIN public.world_snapshots s USING(game_id) WHERE h.game_id=9100 FOR UPDATE OF h FOR SHARE OF s;
 SELECT seq_tup_read+idx_tup_fetch-before_reads INTO STRICT warm_reads FROM pg_stat_xact_user_tables WHERE relid='public.gameplay_state_parts'::regclass;
 SELECT canonical_state_json->'tiles' INTO STRICT terrain FROM public.world_turn_states WHERE game_id=9100 FOR UPDATE;
 SELECT seq_tup_read+idx_tup_fetch-before_reads-warm_reads INTO STRICT cold_reads FROM pg_stat_xact_user_tables WHERE relid='public.gameplay_state_parts'::regclass;
 IF warm_reads<>0 OR cold_reads<9800 OR terrain#>>'{0,id}'<>'9800' OR terrain#>>'{9799,id}'<>'1' THEN RAISE EXCEPTION 'bad warm/cold reads or terrain order: %, %',warm_reads,cold_reads; END IF;
 RAISE NOTICE '9800 ordered tiles: warm parts tuples read=%, cold=%',warm_reads,cold_reads;
END $$;
ROLLBACK;
