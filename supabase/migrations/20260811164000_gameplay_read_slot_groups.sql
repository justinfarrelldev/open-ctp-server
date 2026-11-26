-- Restore a turn directly from the header and ordered slots. Do not build a
-- second complete JSONB array of every pass and then take it apart again.
BEGIN;
CREATE FUNCTION public.gameplay_read_slot_group(target bigint, keys jsonb, idx integer, first_pos integer, amt integer)
RETURNS jsonb LANGUAGE plpgsql STABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE env jsonb; w jsonb; extra jsonb; m integer; h integer; nm integer; nh integer; found_count bigint; valid boolean;
BEGIN
 SELECT p.payload INTO env FROM public.gameplay_state_parts p WHERE p.game_id=target AND p.section='native_source_turn' AND p.member=keys->>first_pos;
 IF env IS NULL THEN RAISE data_exception USING MESSAGE='missing scheduler slot'; END IF;
 IF amt=1 AND keys->>first_pos='slot:'||idx THEN RETURN env; END IF;
 IF amt<2 OR amt>jsonb_array_length(keys)-first_pos OR keys->>first_pos IS DISTINCT FROM 'archive-slot:'||idx
    OR jsonb_typeof(env) IS DISTINCT FROM 'array' OR jsonb_array_length(env)<>3
    OR jsonb_typeof(env#>'{0,work}') IS DISTINCT FROM 'object'
    OR jsonb_typeof(env->1) IS DISTINCT FROM 'number' OR env->>1 !~ '^-?[0-9]+$'
    OR jsonb_typeof(env->2) IS DISTINCT FROM 'number' OR env->>2 !~ '^-?[0-9]+$' THEN
  RAISE data_exception USING MESSAGE='invalid scheduler pass archive';
 END IF;
 m:=(env->>1)::integer;h:=(env->>2)::integer;
 -- Bound negative counts before abs(); widen before summing two counts.
 IF m <= -amt OR m >= amt OR h <= -amt OR h >= amt OR abs(m::bigint)+abs(h::bigint)<>amt-1 THEN RAISE data_exception USING MESSAGE='invalid archive count'; END IF;
 nm:=abs(m);nh:=abs(h);w:=env#>'{0,work}';
 WITH expected AS (
  SELECT j, 'pass:'||idx||CASE WHEN j<nm THEN ':m:'||j ELSE ':h:'||(j-nm) END AS member,
   CASE WHEN j<nm THEN CASE WHEN m<0 AND j=nm-1 THEN 'matching' ELSE 'matching_history' END
    ELSE CASE WHEN h<0 AND j=nm+nh-1 THEN 'human_sort' ELSE 'human_sort_history' END END AS field
  FROM generate_series(0,amt-2) j
 ), vals AS MATERIALIZED (
  SELECT e.j,e.field,p.payload FROM expected e JOIN public.gameplay_state_parts p ON p.game_id=target AND p.section='native_source_turn' AND p.member=e.member
  WHERE e.member=keys->>(first_pos+1+e.j)
 ), fields AS (
  SELECT field,jsonb_agg(payload ORDER BY j) AS v,count(*) AS n,true AS valid FROM vals WHERE field IN ('matching_history','human_sort_history') GROUP BY field
  UNION ALL SELECT field,payload,1,jsonb_typeof(payload)='object' FROM vals WHERE field IN ('matching','human_sort')
 ) SELECT jsonb_object_agg(f.field,f.v),sum(f.n),bool_and(f.valid AND NOT (w ? f.field)) INTO extra,found_count,valid FROM fields f;
 IF found_count IS DISTINCT FROM (amt-1)::bigint OR valid IS DISTINCT FROM true THEN RAISE data_exception USING MESSAGE='invalid or missing archive member'; END IF;
 RETURN jsonb_set(env->0,'{work}',w||extra);
END $$;
CREATE FUNCTION public.gameplay_read_scheduler_turn(target bigint, keys jsonb)
RETURNS jsonb LANGUAGE plpgsql STABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE header jsonb; slots jsonb;
BEGIN
 SELECT p.payload INTO header FROM public.gameplay_state_parts p WHERE p.game_id=target AND p.section='native_source_turn' AND p.member='header';
 IF jsonb_typeof(header->'scheduler') IS DISTINCT FROM 'object' OR (header->'scheduler') ? 'slots' THEN RAISE data_exception USING MESSAGE='invalid scheduler header'; END IF;
 SELECT jsonb_agg(public.gameplay_read_slot_group(target,keys,g.slot_index,g.first_pos,g.member_count) ORDER BY g.slot_index) INTO slots FROM public.gameplay_scheduler_slot_groups(keys) g;
 RETURN jsonb_set(header,'{scheduler,slots}',coalesce(slots,'[]'::jsonb));
END $$;
CREATE OR REPLACE FUNCTION public.gameplay_read_sections(target bigint, wanted text[])
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(jsonb_object_agg(h.section,CASE WHEN NOT h.manifest THEN h.payload
  WHEN h.section='native_source_turn' THEN public.gameplay_read_scheduler_turn(target,h.payload)
  ELSE public.gameplay_require_collection(jsonb_array_length(h.payload),coalesce((
   SELECT jsonb_agg(p.payload ORDER BY m.position) FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY m(member,position)
   JOIN public.gameplay_state_parts p ON p.game_id=target AND p.section=h.section AND p.member=m.member
  ),'[]'::jsonb)) END),'{}'::jsonb) FROM public.gameplay_state_parts h WHERE h.game_id=target AND h.member='' AND (wanted IS NULL OR h.section=ANY(wanted));
$$;
REVOKE ALL ON FUNCTION public.gameplay_read_slot_group(bigint,jsonb,integer,integer,integer),public.gameplay_read_scheduler_turn(bigint,jsonb) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_read_slot_group(bigint,jsonb,integer,integer,integer),public.gameplay_read_scheduler_turn(bigint,jsonb) TO service_role;
COMMIT;
