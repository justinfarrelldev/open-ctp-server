-- One mutable turn header, one value per world section/entity. Canonical
-- JSON is a read projection, not a second persisted copy of the world.
ALTER TABLE public.world_turn_states RENAME TO world_turn_heads;

CREATE FUNCTION public.gameplay_section_rows(name text, val jsonb)
RETURNS TABLE(section text, member text, manifest boolean, payload jsonb)
LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH shape AS (SELECT jsonb_typeof(val)='array' AND name IN
  ('tiles','units','armies','cities','nations','players','overlays','trade_routes','fog') AS split),
 candidates AS (
  SELECT CASE WHEN name<>'fog' AND jsonb_typeof(item->'id')='string' AND item->>'id'<>''
       THEN 'id:'||(item->>'id') ELSE '#'||(n-1)::text END AS k, n, item
  FROM shape, jsonb_array_elements(CASE WHEN split THEN val ELSE '[]'::jsonb END) WITH ORDINALITY a(item,n)
 ), items AS MATERIALIZED (
  SELECT CASE WHEN count(*) OVER (PARTITION BY k)>1 THEN '#'||(n-1)::text ELSE k END AS k,n,item FROM candidates
 ) SELECT name, '', split, CASE WHEN split THEN coalesce((SELECT jsonb_agg(k ORDER BY n) FROM items),'[]'::jsonb) ELSE val END FROM shape
 UNION ALL SELECT name,k,false,item FROM items;
$$;

-- Only expand collections whose value actually changed. Within those
-- collections only differing members, deletions, or ordering are written.
CREATE FUNCTION public.gameplay_replace_sections(target bigint, previous jsonb, updated jsonb)
RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(updated) IS DISTINCT FROM 'object' THEN RAISE EXCEPTION 'canonical state must be an object'; END IF;
 WITH changed AS MATERIALIZED (
  SELECT coalesce(a.key,b.key) AS name,a.value AS old,b.value AS new
  FROM jsonb_each(previous) a FULL JOIN jsonb_each(updated) b USING(key)
  WHERE a.value IS DISTINCT FROM b.value
 ), old_rows AS MATERIALIZED (SELECT r.* FROM changed c, public.gameplay_section_rows(c.name,c.old) r WHERE c.old IS NOT NULL),
 new_rows AS MATERIALIZED (SELECT r.* FROM changed c, public.gameplay_section_rows(c.name,c.new) r WHERE c.new IS NOT NULL),
 removed AS (DELETE FROM public.gameplay_state_parts p USING old_rows o WHERE p.game_id=target AND (p.section,p.member)=(o.section,o.member)
 AND NOT EXISTS(SELECT FROM new_rows n WHERE (n.section,n.member)=(o.section,o.member)))
 INSERT INTO public.gameplay_state_parts(game_id,section,member,manifest,payload)
 SELECT target,n.* FROM new_rows n LEFT JOIN old_rows o USING(section,member)
 WHERE (n.manifest,n.payload) IS DISTINCT FROM (o.manifest,o.payload)
 ON CONFLICT(game_id,section,member) DO UPDATE SET manifest=excluded.manifest,payload=excluded.payload;
END $$;

-- Transfer once before dropping the old column; do not discard local saves.
SELECT public.gameplay_replace_sections(game_id,'{}',canonical_state_json) FROM public.world_turn_heads WHERE canonical_state_json IS NOT NULL;
ALTER TABLE public.world_turn_heads DROP COLUMN canonical_state_json;
CREATE VIEW public.world_turn_states WITH (security_invoker=true) AS
 SELECT h.*, CASE WHEN h.state_schema_version=1 THEN public.gameplay_read_state_parts(h.game_id) END AS canonical_state_json FROM public.world_turn_heads h;
ALTER VIEW public.world_turn_states ALTER created_at SET DEFAULT now();
ALTER VIEW public.world_turn_states ALTER updated_at SET DEFAULT now();
ALTER VIEW public.world_turn_states ALTER state_schema_version SET DEFAULT 0;
ALTER VIEW public.world_turn_states ALTER revision SET DEFAULT 0;
ALTER VIEW public.world_turn_states ALTER last_event_sequence SET DEFAULT 0;

CREATE FUNCTION public.gameplay_store_world() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.state_schema_version=1 AND jsonb_typeof(NEW.canonical_state_json) IS DISTINCT FROM 'object' THEN RAISE EXCEPTION 'canonical state must be an object'; END IF;
 IF TG_OP='INSERT' THEN
  INSERT INTO public.world_turn_heads(game_id,created_at,updated_at,turn_number,current_player_index,active_player_order_json,recalculation_count,rng_state,ratings_json,pollution_json,last_recalculated_at,state_schema_version,revision,last_event_sequence)
  VALUES(NEW.game_id,NEW.created_at,NEW.updated_at,NEW.turn_number,NEW.current_player_index,NEW.active_player_order_json,NEW.recalculation_count,NEW.rng_state,NEW.ratings_json,NEW.pollution_json,NEW.last_recalculated_at,NEW.state_schema_version,NEW.revision,NEW.last_event_sequence);
  IF NEW.state_schema_version=1 THEN PERFORM public.gameplay_replace_sections(NEW.game_id,'{}',NEW.canonical_state_json); END IF;
 ELSE
  IF NEW.game_id IS DISTINCT FROM OLD.game_id THEN RAISE EXCEPTION 'cannot change gameplay identity'; END IF;
  UPDATE public.world_turn_heads SET created_at=NEW.created_at,updated_at=NEW.updated_at,turn_number=NEW.turn_number,current_player_index=NEW.current_player_index,active_player_order_json=NEW.active_player_order_json,recalculation_count=NEW.recalculation_count,rng_state=NEW.rng_state,ratings_json=NEW.ratings_json,pollution_json=NEW.pollution_json,last_recalculated_at=NEW.last_recalculated_at,state_schema_version=NEW.state_schema_version,revision=NEW.revision,last_event_sequence=NEW.last_event_sequence WHERE game_id=OLD.game_id AND revision=OLD.revision;
  IF NOT FOUND THEN RETURN NULL; END IF;
  IF NEW.canonical_state_json IS DISTINCT FROM OLD.canonical_state_json THEN PERFORM public.gameplay_replace_sections(NEW.game_id,coalesce(OLD.canonical_state_json,'{}'),NEW.canonical_state_json); END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER world_state_write INSTEAD OF INSERT OR UPDATE ON public.world_turn_states FOR EACH ROW EXECUTE FUNCTION public.gameplay_store_world();
REVOKE ALL ON public.world_turn_states FROM PUBLIC,anon,authenticated;
GRANT SELECT,INSERT,UPDATE,DELETE ON public.world_turn_states TO service_role;
REVOKE ALL ON FUNCTION public.gameplay_replace_sections(bigint,jsonb,jsonb),public.gameplay_store_world(),public.gameplay_section_rows(text,jsonb) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_replace_sections(bigint,jsonb,jsonb),public.gameplay_store_world(),public.gameplay_section_rows(text,jsonb) TO service_role;
