-- Neutral barbarians use the ordinary persisted AI authority/receipt pipeline,
-- but are not one of the host's (at most eight) empire participants.
ALTER TABLE public.game_players
    ADD COLUMN is_barbarian boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT barbarian_controller_is_ai CHECK (NOT is_barbarian OR controller_kind = 'ai');
CREATE UNIQUE INDEX game_players_one_barbarian_actor
    ON public.game_players (game_id) WHERE is_barbarian;
