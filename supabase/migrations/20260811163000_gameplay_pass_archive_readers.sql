-- Read legacy and archived slots in the same ordered section. Discovery
-- needs the header and member identities, not pass values or slot bodies.
BEGIN;
CREATE FUNCTION public.gameplay_scheduler_slot_groups(keys jsonb)
RETURNS TABLE(slot_index integer, first_pos integer, member_count integer)
LANGUAGE plpgsql IMMUTABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE lim integer:=jsonb_array_length(keys);pos integer:=1;prefix text;f text;n integer;
BEGIN
 IF keys->>0 IS DISTINCT FROM 'header' THEN RAISE data_exception USING MESSAGE='missing scheduler header'; END IF;
 slot_index:=0;
 WHILE pos<lim LOOP
  first_pos:=pos;
  IF keys->>pos='slot:'||slot_index THEN pos:=pos+1;
  ELSIF keys->>pos='archive-slot:'||slot_index THEN
   pos:=pos+1;
   FOREACH f IN ARRAY ARRAY['m','h'] LOOP
    prefix:='pass:'||slot_index||':'||f||':';n:=0;
    WHILE pos<lim AND keys->>pos=prefix||n LOOP pos:=pos+1;n:=n+1; END LOOP;
   END LOOP;
   IF pos-first_pos=1 THEN RAISE data_exception USING MESSAGE='empty archive manifest'; END IF;
  ELSE RAISE data_exception USING MESSAGE='invalid scheduler slot manifest'; END IF;
  member_count:=pos-first_pos; RETURN NEXT; slot_index:=slot_index+1;
 END LOOP;
END $$;

CREATE FUNCTION public.gameplay_slot_group_value(idx integer, keys jsonb, items jsonb, first_pos integer, member_count integer)
RETURNS jsonb LANGUAGE plpgsql IMMUTABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE slot record;
BEGIN
 SELECT * INTO STRICT slot FROM public.gameplay_join_archive_slot(idx,keys,items,first_pos);
 IF slot.consumed<>member_count THEN RAISE data_exception USING MESSAGE='unclaimed archive members'; END IF;
 RETURN slot.value;
END $$;
CREATE OR REPLACE FUNCTION public.gameplay_unpack_members(section text, keys jsonb, members jsonb)
RETURNS jsonb LANGUAGE plpgsql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE slots jsonb;
BEGIN
 PERFORM public.gameplay_require_collection(jsonb_array_length(keys),members);
 IF section IS DISTINCT FROM 'native_source_turn' THEN RETURN members; END IF;
 IF jsonb_typeof(members#>'{0,scheduler}') IS DISTINCT FROM 'object' OR (members#>'{0,scheduler}') ? 'slots' THEN
  RAISE data_exception USING MESSAGE='invalid scheduler header'; END IF;
 -- Most existing worlds are still plain slot manifests. Keep the original
 -- array projection rather than materializing each potentially large slot.
 IF NOT EXISTS(SELECT FROM jsonb_array_elements_text(keys) k(v) WHERE starts_with(v,'archive-slot:')) THEN
  PERFORM 1 FROM public.gameplay_scheduler_slot_groups(keys);
  RETURN jsonb_set(members->0,'{scheduler,slots}',members-0);
 END IF;
 SELECT coalesce(jsonb_agg(CASE WHEN g.member_count=1 THEN members->g.first_pos ELSE public.gameplay_slot_group_value(g.slot_index,keys,members,g.first_pos,g.member_count) END ORDER BY g.slot_index),'[]'::jsonb)
 INTO slots FROM public.gameplay_scheduler_slot_groups(keys) g;
 RETURN jsonb_set(members->0,'{scheduler,slots}',slots);
END $$;

CREATE FUNCTION public.gameplay_discovery_header(target bigint,keys jsonb)
RETURNS jsonb LANGUAGE plpgsql STABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE header jsonb;
BEGIN
 PERFORM 1 FROM public.gameplay_scheduler_slot_groups(keys);
 IF EXISTS(SELECT FROM jsonb_array_elements_text(keys) m(k) WHERE NOT EXISTS(
   SELECT FROM public.gameplay_state_parts p WHERE p.game_id=target AND p.section='native_source_turn' AND p.member=m.k)) THEN
  RAISE data_exception USING MESSAGE='missing scheduler member'; END IF;
 SELECT p.payload INTO header FROM public.gameplay_state_parts p WHERE p.game_id=target AND p.section='native_source_turn' AND p.member='header';
 IF jsonb_typeof(header->'scheduler') IS DISTINCT FROM 'object' OR (header->'scheduler') ? 'slots' THEN RAISE data_exception USING MESSAGE='invalid scheduler header'; END IF;
 RETURN header;
END $$;
CREATE OR REPLACE FUNCTION public.gameplay_discovery_turn(target bigint)
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce((SELECT jsonb_build_object('native_source_turn',jsonb_build_object('stage',t.val->'stage',
 'events',jsonb_build_object('selected_actor',t.val#>'{events,selected_actor}')))
 FROM public.gameplay_state_parts h CROSS JOIN LATERAL (
  SELECT CASE WHEN h.manifest THEN public.gameplay_discovery_header(target,h.payload) ELSE h.payload END AS val OFFSET 0
 ) t WHERE h.game_id=target AND h.section='native_source_turn' AND h.member=''),'{}'::jsonb);
$$;
REVOKE ALL ON FUNCTION public.gameplay_scheduler_slot_groups(jsonb),public.gameplay_slot_group_value(integer,jsonb,jsonb,integer,integer),public.gameplay_discovery_header(bigint,jsonb) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_scheduler_slot_groups(jsonb),public.gameplay_slot_group_value(integer,jsonb,jsonb,integer,integer),public.gameplay_discovery_header(bigint,jsonb) TO service_role;
COMMIT;
