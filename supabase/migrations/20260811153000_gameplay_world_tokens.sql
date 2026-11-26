-- Invalidate once per affected game and statement trigger, never per terrain row.
CREATE TABLE public.gameplay_world_tokens (
 game_id bigint PRIMARY KEY REFERENCES public.world_turn_heads(game_id) ON DELETE CASCADE,
 token uuid NOT NULL DEFAULT gen_random_uuid()
);
ALTER TABLE public.gameplay_world_tokens ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.gameplay_world_tokens FROM PUBLIC,anon,authenticated,service_role;
-- Row-locking SELECT requires UPDATE privilege on at least one column.
GRANT SELECT, UPDATE(token) ON public.gameplay_world_tokens TO service_role;
CREATE FUNCTION public.gameplay_new_world_token() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN NEW.token := gen_random_uuid(); RETURN NEW; END $$;
CREATE TRIGGER gameplay_new_token BEFORE UPDATE ON public.gameplay_world_tokens
 FOR EACH ROW EXECUTE FUNCTION public.gameplay_new_world_token();

CREATE FUNCTION public.gameplay_initialize_world_token() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN INSERT INTO public.gameplay_world_tokens(game_id) VALUES(NEW.game_id); RETURN NULL; END $$;
CREATE TRIGGER gameplay_initialize_token AFTER INSERT ON public.world_turn_heads
 FOR EACH ROW EXECUTE FUNCTION public.gameplay_initialize_world_token();
INSERT INTO public.gameplay_world_tokens(game_id) SELECT game_id FROM public.world_turn_heads
 ON CONFLICT(game_id) DO NOTHING;

CREATE FUNCTION public.gameplay_invalidate_world_tokens() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 -- The BEFORE UPDATE trigger always generates the replacement UUID; even an
 -- explicit UPDATE by the row-locking role cannot restore an old token.
 IF TG_OP='INSERT' THEN
  UPDATE public.gameplay_world_tokens SET token=token WHERE game_id IN (SELECT game_id FROM new_parts);
 ELSIF TG_OP='DELETE' THEN
  UPDATE public.gameplay_world_tokens SET token=token WHERE game_id IN (SELECT game_id FROM old_parts);
 ELSIF TG_OP='UPDATE' THEN
  UPDATE public.gameplay_world_tokens SET token=token WHERE game_id IN (SELECT game_id FROM old_parts UNION SELECT game_id FROM new_parts);
 ELSE
  UPDATE public.gameplay_world_tokens SET token=token;
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER gameplay_parts_insert AFTER INSERT ON public.gameplay_state_parts REFERENCING NEW TABLE AS new_parts FOR EACH STATEMENT EXECUTE FUNCTION public.gameplay_invalidate_world_tokens();
CREATE TRIGGER gameplay_parts_update AFTER UPDATE ON public.gameplay_state_parts REFERENCING OLD TABLE AS old_parts NEW TABLE AS new_parts FOR EACH STATEMENT EXECUTE FUNCTION public.gameplay_invalidate_world_tokens();
CREATE TRIGGER gameplay_parts_delete AFTER DELETE ON public.gameplay_state_parts REFERENCING OLD TABLE AS old_parts FOR EACH STATEMENT EXECUTE FUNCTION public.gameplay_invalidate_world_tokens();
CREATE TRIGGER gameplay_parts_truncate AFTER TRUNCATE ON public.gameplay_state_parts FOR EACH STATEMENT EXECUTE FUNCTION public.gameplay_invalidate_world_tokens();
REVOKE ALL ON FUNCTION public.gameplay_new_world_token(),public.gameplay_initialize_world_token(),public.gameplay_invalidate_world_tokens() FROM PUBLIC,anon,authenticated,service_role;
