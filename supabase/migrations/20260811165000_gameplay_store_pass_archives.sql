-- Stable physical positions for matching and human Sort passes. Moving the
-- current record into history keeps its tuple; CAS, receipts, events and the
-- outbox remain under the original participant/command transactions.
BEGIN;
LOCK TABLE public.gameplay_state_parts IN SHARE ROW EXCLUSIVE MODE;
CREATE OR REPLACE FUNCTION public.gameplay_section_rows(name text,val jsonb)
RETURNS TABLE(section text,member text,manifest boolean,payload jsonb)
LANGUAGE plpgsql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF name='native_source_turn' AND jsonb_typeof(val#>'{scheduler,slots}')='array' THEN
  RETURN QUERY WITH groups AS MATERIALIZED (
   SELECT s.n,r.* FROM jsonb_array_elements(val#>'{scheduler,slots}') WITH ORDINALITY s(item,n),
    public.gameplay_scheduler_archive_rows((s.n-1)::integer,s.item) r
  ) SELECT name,''::text,true,'["header"]'::jsonb||coalesce(jsonb_agg(g.member ORDER BY g.n,g.row_order),'[]'::jsonb) FROM groups g
    UNION ALL SELECT name,'header',false,val#-'{scheduler,slots}'
    UNION ALL SELECT name,g.member,false,g.payload FROM groups g;
 ELSE RETURN QUERY SELECT * FROM public.gameplay_flat_section_rows(name,val); END IF;
END $$;

-- Process one slot at a time, not a second materialized copy of the entire
-- database. Do not rewrite any slot/header that stays flat. Existing token
-- triggers invalidate a published world if and only if its parts changed.
DO $$ DECLARE h record;s record;r record;val jsonb;keys text[];changed boolean;
BEGIN
 FOR h IN SELECT game_id,payload FROM public.gameplay_state_parts WHERE section='native_source_turn' AND member='' AND manifest LOOP
  keys:=ARRAY['header'];changed:=false;
  IF h.payload->>0 IS DISTINCT FROM 'header' THEN RAISE data_exception USING MESSAGE='missing scheduler header during upgrade';END IF;
  FOR s IN SELECT k,(n-2)::integer AS idx FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY a(k,n) WHERE n>1 ORDER BY n LOOP
   IF s.k IS DISTINCT FROM 'slot:'||s.idx THEN RAISE data_exception USING MESSAGE='invalid legacy scheduler manifest'; END IF;
   SELECT payload INTO STRICT val FROM public.gameplay_state_parts WHERE game_id=h.game_id AND section='native_source_turn' AND member=s.k;
   FOR r IN SELECT * FROM public.gameplay_scheduler_archive_rows(s.idx,val) ORDER BY row_order LOOP
    keys:=array_append(keys,r.member);
    IF r.member<>s.k THEN
     INSERT INTO public.gameplay_state_parts(game_id,section,member,manifest,payload) VALUES(h.game_id,'native_source_turn',r.member,false,r.payload);
     IF r.row_order=0 THEN DELETE FROM public.gameplay_state_parts WHERE game_id=h.game_id AND section='native_source_turn' AND member=s.k;END IF;
     changed:=true;
    END IF;
   END LOOP;
  END LOOP;
  IF changed THEN UPDATE public.gameplay_state_parts SET payload=to_jsonb(keys) WHERE game_id=h.game_id AND section='native_source_turn' AND member=''; END IF;
 END LOOP;
END $$;

-- A versioned entry point prevents new writers from sending archive keys to
-- an older DB. Conversely, old binaries know only slot:N. Translate their
-- source-turn delta against the locked logical section, retaining the normal
-- direct path for unrelated sections. Never acknowledge an orphan slot write.
CREATE FUNCTION public.gameplay_apply_archive_parts(target bigint,patch jsonb)
RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(patch->'set') IS DISTINCT FROM 'array' OR jsonb_typeof(patch->'delete') IS DISTINCT FROM 'array' THEN RAISE data_exception USING MESSAGE='invalid gameplay state patch'; END IF;
 DELETE FROM public.gameplay_state_parts p USING jsonb_to_recordset(patch->'delete') d(section text,member text)
 WHERE p.game_id=target AND p.section=d.section AND p.member=d.member;
 INSERT INTO public.gameplay_state_parts AS p(game_id,section,member,manifest,payload)
 SELECT target,r->>'section',r->>'member',(r->>'manifest')::boolean,r->'payload' FROM jsonb_array_elements(patch->'set') r
 ON CONFLICT(game_id,section,member) DO UPDATE SET manifest=excluded.manifest,payload=excluded.payload WHERE (p.manifest,p.payload) IS DISTINCT FROM (excluded.manifest,excluded.payload);
END $$;
CREATE OR REPLACE FUNCTION public.gameplay_apply_state_parts(target bigint,patch jsonb)
RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE prev jsonb; updated jsonb; rest jsonb;
BEGIN
 IF jsonb_typeof(patch->'set') IS DISTINCT FROM 'array' OR jsonb_typeof(patch->'delete') IS DISTINCT FROM 'array' THEN RAISE data_exception USING MESSAGE='invalid gameplay state patch';END IF;
 IF NOT EXISTS(SELECT FROM jsonb_array_elements(patch->'set') x WHERE x->>'section'='native_source_turn') AND NOT EXISTS(SELECT FROM jsonb_array_elements(patch->'delete') x WHERE x->>'section'='native_source_turn') THEN
  PERFORM public.gameplay_apply_archive_parts(target,patch);RETURN;
 END IF;
 prev:=public.gameplay_read_sections(target,ARRAY['native_source_turn']);
 WITH writes(member,manifest,payload) AS MATERIALIZED (SELECT x->>'member',(x->>'manifest')::boolean,x->'payload' FROM jsonb_array_elements(patch->'set') x WHERE x->>'section'='native_source_turn'),
 removed AS (SELECT member FROM writes UNION ALL SELECT member FROM jsonb_to_recordset(patch->'delete') x(section text,member text) WHERE section='native_source_turn'),
 legacy AS MATERIALIZED (
  SELECT val,jsonb_typeof(val#>'{scheduler,slots}') IS NOT DISTINCT FROM 'array' AS has_slots FROM (SELECT prev->'native_source_turn' val) t WHERE prev ? 'native_source_turn'
 ), slots AS MATERIALIZED (
  SELECT 'slot:'||(n-1)::text AS member,n,item FROM legacy,jsonb_array_elements(CASE WHEN has_slots THEN val#>'{scheduler,slots}' ELSE '[]'::jsonb END) WITH ORDINALITY s(item,n)
 ), original(member,manifest,payload) AS (
  SELECT '',has_slots,CASE WHEN has_slots THEN '["header"]'::jsonb||coalesce((SELECT jsonb_agg(member ORDER BY n) FROM slots),'[]'::jsonb) ELSE val END FROM legacy
  UNION ALL SELECT 'header',false,val#-'{scheduler,slots}' FROM legacy WHERE has_slots UNION ALL SELECT member,false,item FROM slots
 ), rows AS MATERIALIZED (SELECT r.* FROM original r WHERE NOT EXISTS(SELECT FROM removed d WHERE d.member=r.member) UNION ALL SELECT * FROM writes)
 SELECT jsonb_build_object('native_source_turn',CASE WHEN h.manifest THEN public.gameplay_unpack_members('native_source_turn',h.payload,coalesce((SELECT jsonb_agg(r.payload ORDER BY n) FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY m(k,n) JOIN rows r ON r.member=m.k),'[]'::jsonb)) ELSE h.payload END) INTO updated FROM rows h WHERE h.member='';
 PERFORM public.gameplay_replace_sections(target,prev,coalesce(updated,'{}'::jsonb));
 SELECT jsonb_build_object('set',coalesce((SELECT jsonb_agg(x) FROM jsonb_array_elements(patch->'set') x WHERE x->>'section' IS DISTINCT FROM 'native_source_turn'),'[]'::jsonb),'delete',coalesce((SELECT jsonb_agg(x) FROM jsonb_array_elements(patch->'delete') x WHERE x->>'section' IS DISTINCT FROM 'native_source_turn'),'[]'::jsonb)) INTO rest;
 PERFORM public.gameplay_apply_archive_parts(target,rest);
END $$;
REVOKE ALL ON FUNCTION public.gameplay_section_rows(text,jsonb),public.gameplay_apply_state_parts(bigint,jsonb),public.gameplay_apply_archive_parts(bigint,jsonb) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_section_rows(text,jsonb),public.gameplay_apply_state_parts(bigint,jsonb),public.gameplay_apply_archive_parts(bigint,jsonb) TO service_role;
COMMIT;
