UPDATE user_history SET source = 'manual' WHERE source = 'merge';
ALTER TABLE user_history DROP CONSTRAINT user_history_source_chk;
ALTER TABLE user_history ADD CONSTRAINT user_history_source_chk
    CHECK (source IN ('manual', 'onef', 'card', 'cps'));

UPDATE users SET deactivation_source = 'manual' WHERE deactivation_source = 'merge';
ALTER TABLE users DROP CONSTRAINT users_deactivation_source_chk;
ALTER TABLE users ADD CONSTRAINT users_deactivation_source_chk
    CHECK (deactivation_source IS NULL OR deactivation_source IN ('manual', 'onef'));

DROP INDEX IF EXISTS users_merged_into_idx;
ALTER TABLE users DROP COLUMN IF EXISTS merged_into;
