-- Lossless SQL counterparts of stateparts/pass_archives.go. These pure
-- functions do not rewrite any world and do not admit commands or AI data.
BEGIN;
CREATE FUNCTION public.gameplay_scheduler_archive_rows(idx integer, val jsonb)
RETURNS TABLE(row_order integer, member text, payload jsonb)
LANGUAGE plpgsql IMMUTABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE
 w jsonb := val->'work'; names text[] := ARRAY['matching','human_sort'];
 history jsonb[] := ARRAY['[]'::jsonb,'[]'::jsonb]; tail jsonb[] := ARRAY[NULL::jsonb,NULL::jsonb];
 lengths integer[] := ARRAY[0,0]; name text; h text; f integer; off integer := 1; prefix text;
BEGIN
 FOR f IN 1..2 LOOP
  name := names[f]; h := name||'_history';
  IF jsonb_typeof(w->h)='array' THEN
   history[f] := w->h; lengths[f] := jsonb_array_length(history[f]);
   IF lengths[f]>0 THEN w:=w-h; END IF;
  END IF;
  IF jsonb_typeof(w->name)='object' THEN
   tail[f] := w->name; lengths[f] := -(lengths[f]+1); w:=w-name;
  END IF;
 END LOOP;
 row_order:=0;
 IF lengths=ARRAY[0,0] THEN member:='slot:'||idx; payload:=val; RETURN NEXT; RETURN; END IF;
 member:='archive-slot:'||idx; payload:=jsonb_build_array(jsonb_set(val,'{work}',w),lengths[1],lengths[2]); RETURN NEXT;
 FOR f IN 1..2 LOOP
  prefix:='pass:'||idx||CASE f WHEN 1 THEN ':m:' ELSE ':h:' END;
  RETURN QUERY SELECT off+(n-1)::integer,prefix||(n-1)::text,item FROM jsonb_array_elements(history[f]) WITH ORDINALITY a(item,n);
  off:=off+jsonb_array_length(history[f]);
  IF tail[f] IS NOT NULL THEN row_order:=off;member:=prefix||jsonb_array_length(history[f]);payload:=tail[f];RETURN NEXT;off:=off+1;END IF;
 END LOOP;
END $$;

-- first_pos is a zero-based position in the two complete manifest arrays.
-- Check lengths before absolute value or indexing. Never loop using a count
-- from a malformed descriptor that exceeds the remaining actual rows.
CREATE FUNCTION public.gameplay_join_archive_slot(idx integer, keys jsonb, items jsonb, first_pos integer)
RETURNS TABLE(value jsonb, consumed integer)
LANGUAGE plpgsql IMMUTABLE STRICT SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE
 lim integer:=jsonb_array_length(keys); env jsonb:=items->first_pos; w jsonb;
 names text[]:=ARRAY['matching','human_sort']; pos integer; cnt integer; signed_count integer;
 f integer; prefix text; name text; archived jsonb;
BEGIN
 IF jsonb_array_length(items)<>lim OR first_pos<0 OR first_pos>=lim OR keys->>first_pos IS DISTINCT FROM 'archive-slot:'||idx
    OR jsonb_typeof(env) IS DISTINCT FROM 'array' OR jsonb_array_length(env)<>3
    OR jsonb_typeof(env#>'{0,work}') IS DISTINCT FROM 'object' THEN
  RAISE data_exception USING MESSAGE='invalid scheduler pass archive';
 END IF;
 value:=env->0;w:=value->'work';pos:=first_pos+1;
 FOR f IN 1..2 LOOP
  IF jsonb_typeof(env->f) IS DISTINCT FROM 'number' OR env->>f !~ '^-?[0-9]+$' THEN RAISE data_exception USING MESSAGE='invalid archive count'; END IF;
  signed_count:=(env->>f)::integer;
  IF signed_count< -(lim-pos) OR signed_count>lim-pos THEN RAISE data_exception USING MESSAGE='missing archive members'; END IF;
  cnt:=abs(signed_count); prefix:='pass:'||idx||CASE f WHEN 1 THEN ':m:' ELSE ':h:' END;name:=names[f];
  IF EXISTS(SELECT FROM generate_series(0,cnt-1) j WHERE keys->>(pos+j) IS DISTINCT FROM prefix||j) THEN RAISE data_exception USING MESSAGE='reordered archive members';END IF;
  IF signed_count<0 THEN
   IF w ? name OR jsonb_typeof(items->(pos+cnt-1)) IS DISTINCT FROM 'object' THEN RAISE data_exception USING MESSAGE='invalid current archive member';END IF;
   w:=w||jsonb_build_object(name,items->(pos+cnt-1));cnt:=cnt-1;
  END IF;
  IF cnt>0 THEN
   name:=name||'_history';IF w ? name THEN RAISE data_exception USING MESSAGE='duplicate archive history';END IF;
   SELECT jsonb_agg(items->j ORDER BY j) INTO archived FROM generate_series(pos,pos+cnt-1) j;
   w:=w||jsonb_build_object(name,archived);
  END IF;
  pos:=pos+abs(signed_count);
 END LOOP;
 consumed:=pos-first_pos;IF consumed=1 THEN RAISE data_exception USING MESSAGE='empty archive';END IF;
 value:=jsonb_set(value,'{work}',w);RETURN NEXT;
END $$;
REVOKE ALL ON FUNCTION public.gameplay_scheduler_archive_rows(integer,jsonb), public.gameplay_join_archive_slot(integer,jsonb,jsonb,integer) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_scheduler_archive_rows(integer,jsonb), public.gameplay_join_archive_slot(integer,jsonb,jsonb,integer) TO service_role;
COMMIT;
