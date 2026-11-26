-- A move may not rewrite an unchanged tile row or lose collection order.
BEGIN;
DELETE FROM public.gameplay_state_parts WHERE game_id=9100;
DO $$
DECLARE untouched tid; got jsonb;
BEGIN
 PERFORM public.gameplay_apply_state_parts(9100, '{"delete":[],"set":[{"section":"tiles","member":"","manifest":true,"payload":["id:t"]},{"section":"tiles","member":"id:t","manifest":false,"payload":{"id":"t"}},{"section":"units","member":"","manifest":true,"payload":["id:u"]},{"section":"units","member":"id:u","manifest":false,"payload":{"id":"u","x":1}}]}');
 SELECT ctid INTO STRICT untouched FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:t';
 PERFORM public.gameplay_apply_state_parts(9100, '{"delete":[],"set":[{"section":"units","member":"id:u","manifest":false,"payload":{"id":"u","x":2}}]}');
 SELECT public.gameplay_read_state_parts(9100) INTO got;
 IF got <> '{"tiles":[{"id":"t"}],"units":[{"id":"u","x":2}]}' OR untouched IS DISTINCT FROM (SELECT ctid FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:t') THEN RAISE EXCEPTION 'sparse move changed an unrelated row or lost a field: %',got; END IF;
 PERFORM public.gameplay_apply_state_parts(9100, '{"delete":[{"section":"units","member":"id:u"}],"set":[{"section":"units","member":"","manifest":true,"payload":[]}]}');
 IF public.gameplay_read_state_parts(9100)->'units' IS DISTINCT FROM '[]'::jsonb THEN RAISE EXCEPTION 'last member removal lost the empty collection'; END IF;
 DELETE FROM public.gameplay_state_parts WHERE game_id=9100 AND section='tiles' AND member='id:t';
 IF (SELECT canonical_state_json FROM public.gameplay_scheduling_sections WHERE game_id=9100) IS DISTINCT FROM '{}'::jsonb THEN RAISE EXCEPTION 'scheduling read touched or returned unrelated entities'; END IF;
 BEGIN
   PERFORM public.gameplay_read_state_parts(9100);
   RAISE EXCEPTION 'missing persisted entity was silently treated as absent';
 EXCEPTION WHEN data_exception THEN NULL;
 END;
END $$;
ROLLBACK;
