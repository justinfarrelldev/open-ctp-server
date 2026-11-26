-- Use the ordinary game store's SQL contract; inspect physical writes rather
-- than inferring sparse behavior from a successful reconstructed read.
DO $$ DECLARE t tid; u tid; world jsonb; BEGIN
 world := '{"phase":"setup","tiles":[{"id":"b","terrain":"sea"},{"id":"a","terrain":"land"}],"units":[{"id":"mover","tile":"a"},{"id":"other","tile":"b"}],"extra":null}';
 UPDATE public.world_turn_states SET revision=revision+1,canonical_state_json=world WHERE game_id=9100;
 SELECT ctid INTO STRICT t FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:a';
 SELECT ctid INTO STRICT u FROM public.gameplay_state_parts WHERE game_id=9100 AND section='units' AND member='id:other';
 world:=jsonb_set(world,'{units,0,tile}','"b"');
 UPDATE public.world_turn_states SET revision=revision+1,canonical_state_json=world WHERE game_id=9100;
 IF (SELECT canonical_state_json FROM public.world_turn_states WHERE game_id=9100) IS DISTINCT FROM world OR
 t IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:a') OR
 u IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='units' AND member='id:other') THEN RAISE EXCEPTION 'ordinary unit move rewrote unrelated entities or failed to restore state'; END IF;
END $$;
