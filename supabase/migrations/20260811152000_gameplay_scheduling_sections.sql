-- Reconstruct only selected named world sections. The section filter is on
-- the manifest source, before any member rows or TOAST values are accessed.
CREATE FUNCTION public.gameplay_read_sections(target bigint, wanted text[])
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
    SELECT coalesce(jsonb_object_agg(h.section,
        CASE WHEN h.manifest THEN public.gameplay_require_collection(jsonb_array_length(h.payload),coalesce((
            SELECT jsonb_agg(p.payload ORDER BY m.position)
            FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY AS m(member,position)
            JOIN public.gameplay_state_parts p ON p.game_id=target
               AND p.section=h.section AND p.member=m.member
        ), '[]'::jsonb)) ELSE h.payload END), '{}'::jsonb)
    FROM public.gameplay_state_parts h WHERE h.game_id=target AND h.member=''
        AND (wanted IS NULL OR h.section=ANY(wanted));
$$;
CREATE OR REPLACE FUNCTION public.gameplay_read_state_parts(target bigint)
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
    SELECT public.gameplay_read_sections(target,NULL);
$$;
CREATE VIEW public.gameplay_scheduling_sections WITH (security_invoker=true) AS
  SELECT h.game_id, h.revision, h.state_schema_version, s.canonical_state_json
  FROM public.world_turn_heads h CROSS JOIN LATERAL (
    SELECT public.gameplay_read_sections(h.game_id, ARRAY['players','barbarians','phase','policy','terminal',
        'diplomatic_reply_actor','diplomatic_proposals','native_diplomacy','native_source_turn']) AS canonical_state_json OFFSET 0
  ) s;
REVOKE ALL ON FUNCTION public.gameplay_read_sections(bigint,text[]) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_read_sections(bigint,text[]) TO service_role;
CREATE VIEW public.gameplay_timer_sections WITH (security_invoker=true) AS
  SELECT h.game_id,h.revision,h.state_schema_version,s.canonical_state_json
  FROM public.world_turn_heads h CROSS JOIN LATERAL (
    SELECT public.gameplay_read_sections(h.game_id, ARRAY['players','phase','policy','terminal']) AS canonical_state_json OFFSET 0
  ) s;
REVOKE ALL ON public.gameplay_timer_sections FROM PUBLIC,anon,authenticated;
GRANT SELECT ON public.gameplay_timer_sections TO service_role;
REVOKE ALL ON public.gameplay_scheduling_sections FROM PUBLIC,anon,authenticated;
GRANT SELECT ON public.gameplay_scheduling_sections TO service_role;
