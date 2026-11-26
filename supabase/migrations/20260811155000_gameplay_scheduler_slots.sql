-- A scheduler changes a few participants at a time. Keep their ordered slot
-- values separate from the turn's small frontier and the scheduler metadata.
BEGIN;
LOCK TABLE public.gameplay_state_parts IN SHARE ROW EXCLUSIVE MODE;
ALTER FUNCTION public.gameplay_section_rows(text,jsonb) RENAME TO gameplay_flat_section_rows;
CREATE FUNCTION public.gameplay_section_rows(name text, val jsonb)
RETURNS TABLE(section text, member text, manifest boolean, payload jsonb)
LANGUAGE plpgsql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF name='native_source_turn' AND jsonb_typeof(val#>'{scheduler,slots}')='array' THEN
  RETURN QUERY WITH slots AS MATERIALIZED (
   SELECT 'slot:'||(n-1)::text AS k,n,item FROM jsonb_array_elements(val#>'{scheduler,slots}') WITH ORDINALITY s(item,n)
  ) SELECT name,''::text,true,'["header"]'::jsonb || coalesce(jsonb_agg(k ORDER BY n),'[]'::jsonb) FROM slots
    UNION ALL SELECT name,'header',false,val #- '{scheduler,slots}'
    UNION ALL SELECT name,k,false,item FROM slots;
 ELSE
  RETURN QUERY SELECT * FROM public.gameplay_flat_section_rows(name,val);
 END IF;
END $$;

-- Backfill only existing scalar source turns with an array; world headers and
-- receipts do not change. Existing transaction-token triggers invalidate caches.
INSERT INTO public.gameplay_state_parts(game_id,section,member,manifest,payload)
 SELECT p.game_id,r.* FROM public.gameplay_state_parts p,
 LATERAL public.gameplay_section_rows(p.section,p.payload) r
 WHERE p.section='native_source_turn' AND p.member='' AND NOT p.manifest
 AND jsonb_typeof(p.payload#>'{scheduler,slots}')='array'
ON CONFLICT(game_id,section,member) DO UPDATE SET manifest=excluded.manifest,payload=excluded.payload;

CREATE FUNCTION public.gameplay_unpack_members(section text, keys jsonb, members jsonb)
RETURNS jsonb LANGUAGE plpgsql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM public.gameplay_require_collection(jsonb_array_length(keys),members);
 IF section='native_source_turn' THEN
  IF keys->>0 IS DISTINCT FROM 'header' OR jsonb_typeof(members#>'{0,scheduler}') IS DISTINCT FROM 'object'
     OR (members#>'{0,scheduler}') ? 'slots'
     OR EXISTS (SELECT FROM jsonb_array_elements_text(keys) WITH ORDINALITY k(v,n) WHERE n>1 AND v IS DISTINCT FROM 'slot:'||(n-2)::text) THEN
   RAISE data_exception USING MESSAGE='invalid scheduler slot manifest';
  END IF;
  RETURN jsonb_set(members->0,'{scheduler,slots}',members-0);
 END IF;
 RETURN members;
END $$;

CREATE OR REPLACE FUNCTION public.gameplay_read_sections(target bigint, wanted text[])
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(jsonb_object_agg(h.section,
  CASE WHEN h.manifest THEN public.gameplay_unpack_members(h.section,h.payload,coalesce((
    SELECT jsonb_agg(p.payload ORDER BY m.position)
    FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY m(member,position)
    JOIN public.gameplay_state_parts p ON p.game_id=target AND p.section=h.section AND p.member=m.member
  ),'[]'::jsonb)) ELSE h.payload END),'{}'::jsonb)
 FROM public.gameplay_state_parts h WHERE h.game_id=target AND h.member=''
 AND (wanted IS NULL OR h.section=ANY(wanted));
$$;
REVOKE ALL ON FUNCTION public.gameplay_section_rows(text,jsonb),public.gameplay_unpack_members(text,jsonb,jsonb) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_section_rows(text,jsonb),public.gameplay_unpack_members(text,jsonb,jsonb) TO service_role;
COMMIT;
