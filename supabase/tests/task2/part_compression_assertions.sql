BEGIN;
DO $$ DECLARE actual text; image jsonb := to_jsonb(repeat('scheduler history ', 10000)); BEGIN
 IF NOT EXISTS (SELECT FROM part_compression_baseline) OR EXISTS (
   SELECT * FROM part_compression_baseline EXCEPT SELECT p.section,p.member,p.ctid,p.xmin::text,t.token,pg_relation_filenode(p.tableoid)
   FROM public.gameplay_state_parts p JOIN public.gameplay_world_tokens t USING(game_id) WHERE p.game_id=9100
 ) THEN RAISE EXCEPTION 'compression migration rewrote populated state'; END IF;
 -- The disposable PG16 test image supports LZ4. Check an actual new datum,
 -- not just the catalog setting, and read it back through the ordinary view.
 UPDATE public.gameplay_state_parts SET payload=image WHERE game_id=9100 AND section='native_source_turn' AND member='slot:1';
 SELECT pg_column_compression(payload) INTO STRICT actual FROM public.gameplay_state_parts WHERE game_id=9100 AND section='native_source_turn' AND member='slot:1';
 IF actual IS DISTINCT FROM 'lz4' THEN RAISE EXCEPTION 'expected lz4 for changed part, got %',actual; END IF;
 IF (SELECT canonical_state_json #> '{native_source_turn,scheduler,slots,1}' FROM public.world_turn_states WHERE game_id=9100) IS DISTINCT FROM image THEN RAISE EXCEPTION 'changed part did not round trip'; END IF;
END $$;
ROLLBACK;
DROP TABLE part_compression_baseline;
