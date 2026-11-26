-- Independently writable canonical sections and ordered collection members.
-- A manifest is a list of member keys, not a second copy of entity data.
CREATE TABLE public.gameplay_state_parts (
    game_id bigint NOT NULL REFERENCES public.world_turn_states(game_id) ON DELETE CASCADE,
    section text NOT NULL,
    member text NOT NULL,
    manifest boolean NOT NULL,
    payload jsonb NOT NULL,
    PRIMARY KEY (game_id, section, member),
    CHECK (NOT manifest OR (member = '' AND jsonb_typeof(payload) = 'array'))
);
ALTER TABLE public.gameplay_state_parts ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.gameplay_state_parts FROM PUBLIC, anon, authenticated;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.gameplay_state_parts TO service_role;

-- Invoked inside the command transaction after the game's row lock/revision
-- check. This routine does not commit, create revisions, or accept commands.
CREATE FUNCTION public.gameplay_apply_state_parts(target bigint, patch jsonb)
RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog AS $$
BEGIN
    IF jsonb_typeof(patch->'set') IS DISTINCT FROM 'array' OR
       jsonb_typeof(patch->'delete') IS DISTINCT FROM 'array' THEN
        RAISE EXCEPTION 'invalid gameplay state patch';
    END IF;
    DELETE FROM public.gameplay_state_parts p
    USING jsonb_to_recordset(patch->'delete') AS d(section text, member text)
    WHERE p.game_id = target AND p.section = d.section AND p.member = d.member;
    INSERT INTO public.gameplay_state_parts AS p(game_id, section, member, manifest, payload)
    SELECT target, r->>'section', r->>'member', (r->>'manifest')::boolean, r->'payload'
    FROM jsonb_array_elements(patch->'set') AS rows(r)
    ON CONFLICT (game_id,section,member) DO UPDATE
       SET manifest=excluded.manifest, payload=excluded.payload
       WHERE (p.manifest,p.payload) IS DISTINCT FROM (excluded.manifest,excluded.payload);
END $$;

-- A missing member is corruption, not an empty or shortened collection.
CREATE FUNCTION public.gameplay_require_collection(expected integer, members jsonb)
RETURNS jsonb LANGUAGE plpgsql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
    IF expected <> jsonb_array_length(members) THEN
        RAISE data_exception USING MESSAGE = 'missing gameplay state collection member';
    END IF;
    RETURN members;
END $$;

CREATE FUNCTION public.gameplay_read_state_parts(target bigint)
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path = pg_catalog AS $$
    SELECT coalesce(jsonb_object_agg(h.section,
        CASE WHEN h.manifest THEN public.gameplay_require_collection(jsonb_array_length(h.payload),coalesce((
            SELECT jsonb_agg(p.payload ORDER BY m.position)
            FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY AS m(member,position)
            JOIN public.gameplay_state_parts p ON p.game_id=target
               AND p.section=h.section AND p.member=m.member
        ), '[]'::jsonb)) ELSE h.payload END), '{}'::jsonb)
    FROM public.gameplay_state_parts h WHERE h.game_id=target AND h.member='';
$$;
REVOKE ALL ON FUNCTION public.gameplay_apply_state_parts(bigint,jsonb),public.gameplay_read_state_parts(bigint) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_apply_state_parts(bigint,jsonb),public.gameplay_read_state_parts(bigint) TO service_role;
