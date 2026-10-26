\set ON_ERROR_STOP on
BEGIN;
DO $$
BEGIN
    INSERT INTO public.account (id, name, info, location, email) VALUES
        (9301, 'setup-human', '', '', 'setup-human@example.test'),
        (9302, 'setup-neutral', '', '', 'setup-neutral@example.test'),
        (9303, 'setup-extra', '', '', 'setup-extra@example.test');
    INSERT INTO public.games (id, name, status, style, rules_json, exclusions_json, starting_settlers, starting_gold)
        VALUES (9300, 'setup-parity', 'setup', 'sequential', '[]', '{}', 1, 100);
    INSERT INTO public.game_players (id, game_id, account_id, country, controller_kind)
        VALUES (9304, 9300, 9301, 'Greeks', 'human');
    IF NOT EXISTS (SELECT 1 FROM public.game_players WHERE id = 9304 AND leader_name = '' AND NOT is_barbarian) THEN
        RAISE EXCEPTION 'legacy participant defaults were not preserved';
    END IF;
    UPDATE public.game_players SET leader_name = 'Queen Zoë' WHERE id = 9304;
    IF NOT EXISTS (SELECT 1 FROM public.game_players WHERE id = 9304 AND leader_name = 'Queen Zoë') THEN
        RAISE EXCEPTION 'Unicode civilization leader did not round-trip';
    END IF;
    UPDATE public.game_players SET leader_name = repeat('é', 128) WHERE id = 9304;
    BEGIN
        UPDATE public.game_players SET leader_name = repeat('é', 129) WHERE id = 9304;
        RAISE EXCEPTION 'unbounded leader name was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.game_players SET leader_name = E'line\nbreak' WHERE id = 9304;
        RAISE EXCEPTION 'control character in leader name was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    INSERT INTO public.game_players (id, game_id, account_id, country, controller_kind, is_barbarian)
        VALUES (9305, 9300, 9302, 'Barbarians', 'ai', true);
    IF (SELECT count(*) FROM public.game_players WHERE game_id = 9300 AND NOT is_barbarian) <> 1 THEN
        RAISE EXCEPTION 'neutral barbarian consumed an empire slot';
    END IF;
    BEGIN
        UPDATE public.game_players SET controller_kind = 'human' WHERE id = 9305;
        RAISE EXCEPTION 'neutral barbarian became human-controlled';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.game_players (id, game_id, account_id, country, controller_kind, is_barbarian)
            VALUES (9306, 9300, 9303, 'Other barbarians', 'ai', true);
        RAISE EXCEPTION 'two neutral controllers were accepted for one game';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
END;
$$;
ROLLBACK;
