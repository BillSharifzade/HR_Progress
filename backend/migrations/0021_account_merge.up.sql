-- Duplicate cards: one person, two accounts — the one the 1F sync keeps, and
-- one made outside 1F before 1F knew them or under a misspelt name (by the
-- questionnaire import, or by hand). internal/accounts merges the second into
-- the first: its data moves over, and the duplicate is archived (soft-deleted)
-- with a pointer to the card it became, so old logins and references still
-- resolve to the right person.
ALTER TABLE users ADD COLUMN merged_into uuid REFERENCES users(id);
CREATE INDEX users_merged_into_idx ON users (merged_into) WHERE merged_into IS NOT NULL;

ALTER TABLE users DROP CONSTRAINT users_deactivation_source_chk;
ALTER TABLE users ADD CONSTRAINT users_deactivation_source_chk
    CHECK (deactivation_source IS NULL OR deactivation_source IN ('manual', 'onef', 'merge'));

-- 'merge': the entry recording a merge on the surviving card.
ALTER TABLE user_history DROP CONSTRAINT user_history_source_chk;
ALTER TABLE user_history ADD CONSTRAINT user_history_source_chk
    CHECK (source IN ('manual', 'onef', 'card', 'cps', 'merge'));
