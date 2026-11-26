-- Large AI scheduler parts change during play. Prefer the faster lossless
-- TOAST codec for newly stored values; do not backfill/rewrite old worlds.
-- PostgreSQL builds without LZ4 continue using the existing column default.
DO $$ BEGIN
 IF EXISTS (SELECT FROM pg_catalog.pg_settings
            WHERE name='default_toast_compression' AND 'lz4'=ANY(enumvals)) THEN
  ALTER TABLE public.gameplay_state_parts ALTER COLUMN payload SET COMPRESSION lz4;
 END IF;
END $$;
