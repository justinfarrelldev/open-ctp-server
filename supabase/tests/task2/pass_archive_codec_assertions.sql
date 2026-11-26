-- Verify the SQL storage projection independently of canonical Go encoding.
DO $$
DECLARE val jsonb; keys jsonb; vals jsonb; n integer; rebuilt jsonb;
BEGIN
 FOREACH val IN ARRAY ARRAY[
  '{"goals":[],"work":{"matching_history":[null,9007199254740993],"matching":{"id":1},"human_sort":{"id":3}}}'::jsonb,
  '{"work":{"matching_history":[],"matching":{"unknown":1},"human_sort_history":[1]}}',
  '{"work":{"matching_history":false,"matching":{},"human_sort_history":[],"human_sort":null}}'
 ] LOOP
  SELECT jsonb_agg(member ORDER BY row_order),jsonb_agg(payload ORDER BY row_order) INTO keys,vals
   FROM public.gameplay_scheduler_archive_rows(7,val);
  SELECT a.value,a.consumed INTO STRICT rebuilt,n FROM public.gameplay_join_archive_slot(7,keys,vals,0) a;
  IF rebuilt IS DISTINCT FROM val OR n<>jsonb_array_length(keys) THEN RAISE EXCEPTION 'archive roundtrip lost shape: %',rebuilt; END IF;
 END LOOP;
 SELECT jsonb_agg(member ORDER BY row_order) INTO keys FROM public.gameplay_scheduler_archive_rows(7,
  '{"work":{"matching_history":[{},{}],"matching":{},"human_sort_history":[{}]}}');
 IF keys IS DISTINCT FROM '["archive-slot:7","pass:7:m:0","pass:7:m:1","pass:7:m:2","pass:7:h:0"]'::jsonb THEN RAISE EXCEPTION 'unstable archive positions'; END IF;
 SELECT jsonb_agg(member ORDER BY row_order) INTO keys FROM public.gameplay_scheduler_archive_rows(7,'{"work":{"matching_history":[],"matching":null}}');
 IF keys IS DISTINCT FROM '["slot:7"]'::jsonb THEN RAISE EXCEPTION 'unnecessary archive'; END IF;
 BEGIN PERFORM * FROM public.gameplay_join_archive_slot(7,'["archive-slot:7","pass:7:m:8"]','[[{"work":{}},-1,0],{}]',0);RAISE EXCEPTION 'misbound pass accepted';EXCEPTION WHEN data_exception THEN NULL; END;
 BEGIN PERFORM * FROM public.gameplay_join_archive_slot(7,'["archive-slot:7"]','[[{"work":{}},-2147483648,0]]',0);RAISE EXCEPTION 'oversized count accepted';EXCEPTION WHEN data_exception THEN NULL; END;
END $$;
