-- The worker polls only stage and selected_actor. Validate the same ordered
-- manifest as a full restore, but never fetch/aggregate AI work payloads.
-- Missing member rows still cause gameplay_unpack_members to reject the turn.
CREATE FUNCTION public.gameplay_discovery_turn(target bigint)
RETURNS jsonb LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce((SELECT jsonb_build_object('native_source_turn',jsonb_build_object(
   'stage', turn.val->'stage',
   'events',jsonb_build_object('selected_actor',turn.val#>'{events,selected_actor}')))
 FROM public.gameplay_state_parts h CROSS JOIN LATERAL (
   SELECT CASE WHEN h.manifest THEN public.gameplay_unpack_members(h.section,h.payload,coalesce((
     SELECT jsonb_agg(CASE WHEN m.member='header' THEN p.payload ELSE 'null'::jsonb END ORDER BY m.position)
     FROM jsonb_array_elements_text(h.payload) WITH ORDINALITY m(member,position)
     JOIN public.gameplay_state_parts p ON p.game_id=target AND p.section=h.section AND p.member=m.member
   ),'[]'::jsonb)) ELSE h.payload END AS val OFFSET 0
 ) turn WHERE h.game_id=target AND h.section='native_source_turn' AND h.member=''), '{}'::jsonb);
$$;
CREATE VIEW public.gameplay_ai_discovery_sections WITH (security_invoker=true) AS
 SELECT h.game_id,h.revision,h.state_schema_version,s.canonical_state_json
 FROM public.world_turn_heads h CROSS JOIN LATERAL (
   SELECT public.gameplay_read_sections(h.game_id,ARRAY['players','barbarians','phase','policy','terminal',
     'diplomatic_reply_actor','diplomatic_proposals','native_diplomacy']) || public.gameplay_discovery_turn(h.game_id) AS canonical_state_json OFFSET 0
 ) s;
REVOKE ALL ON FUNCTION public.gameplay_discovery_turn(bigint) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_discovery_turn(bigint) TO service_role;
REVOKE ALL ON public.gameplay_ai_discovery_sections FROM PUBLIC,anon,authenticated;
GRANT SELECT ON public.gameplay_ai_discovery_sections TO service_role;
