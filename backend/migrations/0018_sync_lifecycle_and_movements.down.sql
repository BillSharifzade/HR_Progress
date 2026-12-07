DROP TRIGGER IF EXISTS users_record_movement ON users;
DROP FUNCTION IF EXISTS users_record_movement();
DROP FUNCTION IF EXISTS hrp_norm_position(text);

ALTER TABLE user_history DROP CONSTRAINT IF EXISTS user_history_source_chk;
ALTER TABLE user_history DROP COLUMN IF EXISTS source;

ALTER TABLE onef_sync_runs
    DROP COLUMN IF EXISTS issues,
    DROP COLUMN IF EXISTS reactivated_count,
    DROP COLUMN IF EXISTS deactivated_count;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_deactivation_source_chk;
ALTER TABLE users
    DROP COLUMN IF EXISTS deactivation_source,
    DROP COLUMN IF EXISTS deactivated_at;
