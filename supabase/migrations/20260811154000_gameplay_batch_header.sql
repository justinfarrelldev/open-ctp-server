-- An explicit, consumed predecessor distinguishes batch updates from ordinary
-- one-step updates. It is never stored, inherited by a later write, or exposed
-- through the world_turn_states view. Supplying it requires full evidence.
ALTER TABLE public.world_turn_heads ADD COLUMN batch_base_revision bigint CHECK (batch_base_revision IS NULL);
CREATE INDEX gameplay_receipts_revision_idx ON public.gameplay_command_receipts(game_id,resulting_revision);

CREATE FUNCTION public.gameplay_check_batch_history(target bigint, base_revision bigint, base_sequence bigint, final_revision bigint, final_sequence bigint)
RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE
 receipt record;
 previous_revision bigint := base_revision;
 previous_sequence bigint := base_sequence;
 complete boolean;
BEGIN
 FOR receipt IN SELECT resulting_revision,resulting_event_sequence FROM public.gameplay_command_receipts
  WHERE game_id=target AND resulting_revision>base_revision AND resulting_revision<=final_revision ORDER BY resulting_revision
 LOOP
  IF receipt.resulting_revision<>previous_revision+1 OR receipt.resulting_event_sequence<previous_sequence THEN
   RAISE check_violation USING MESSAGE='nonconsecutive batch receipt';
  END IF;
  -- PK(game_id,sequence) plus the bounds and count prove every sequence
  -- occurs once. Matching ordinals rules out reordered events in a command.
  SELECT count(*)=receipt.resulting_event_sequence-previous_sequence AND coalesce(bool_and(
    e.sequence>previous_sequence AND e.sequence<=receipt.resulting_event_sequence AND
    e.ordinal=e.sequence-previous_sequence-1 AND o.sequence IS NOT NULL AND coalesce(btrim(e.event_id),'')<>''),true)
  INTO complete FROM public.gameplay_events e LEFT JOIN public.gameplay_event_outbox o USING(game_id,sequence)
  WHERE e.game_id=target AND e.revision=receipt.resulting_revision;
  IF NOT complete THEN RAISE check_violation USING MESSAGE='incomplete batch events or outbox'; END IF;
  previous_revision := receipt.resulting_revision;
  previous_sequence := receipt.resulting_event_sequence;
 END LOOP;
 IF final_revision<=base_revision OR (previous_revision,previous_sequence)<>(final_revision,final_sequence) THEN
  RAISE check_violation USING MESSAGE='incomplete batch command history';
 END IF;
END $$;
REVOKE ALL ON FUNCTION public.gameplay_check_batch_history(bigint,bigint,bigint,bigint,bigint) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.gameplay_check_batch_history(bigint,bigint,bigint,bigint,bigint) TO service_role;

CREATE OR REPLACE FUNCTION public.enforce_world_turn_state_v1_ruleset_pin() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.state_schema_version=1 AND NOT EXISTS (
  SELECT FROM public.world_snapshots WHERE game_id=NEW.game_id AND ruleset_canonical_json IS NOT NULL
   AND btrim(ruleset_content_hash)<>'' AND btrim(ruleset_version)<>''
 ) THEN RAISE EXCEPTION 'v1 gameplay state requires pinned immutable ruleset'; END IF;
 IF NEW.batch_base_revision IS NOT NULL THEN
  IF TG_OP<>'UPDATE' OR OLD.state_schema_version<>1 OR NEW.state_schema_version<>1 OR
     NEW.game_id<>OLD.game_id OR NEW.batch_base_revision<>OLD.revision THEN
   RAISE check_violation USING MESSAGE='invalid batch predecessor';
  END IF;
  PERFORM public.gameplay_check_batch_history(OLD.game_id,OLD.revision,OLD.last_event_sequence,NEW.revision,NEW.last_event_sequence);
  NEW.batch_base_revision := NULL;
 ELSIF TG_OP='UPDATE' AND OLD.state_schema_version=1 THEN
  IF NEW.revision<>OLD.revision+1 THEN RAISE EXCEPTION 'v1 gameplay revision must advance exactly one'; END IF;
  IF NEW.last_event_sequence<OLD.last_event_sequence THEN RAISE EXCEPTION 'v1 gameplay event sequence must not decrease'; END IF;
 END IF;
 RETURN NEW;
END $$;
