-- Leader identity belongs to this game's participant/civilization, not accounts
-- or games.name. Empty selects the civilization default at new-game startup.
ALTER TABLE public.game_players
    ADD COLUMN leader_name text NOT NULL DEFAULT '',
    ADD CONSTRAINT game_players_leader_name_valid CHECK (
        char_length(leader_name) <= 128
        AND leader_name !~ '[[:cntrl:]]'
    );
