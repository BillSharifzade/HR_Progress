-- Reverse 0024. Only a set of one campaign fits the old shape; sets that span
-- several are dropped and their groups have to be formed per campaign again.
DELETE FROM learning_group_sets s
WHERE (SELECT count(*) FROM learning_group_set_periods p WHERE p.set_id = s.id) <> 1;

ALTER TABLE learning_group_journal
    ADD COLUMN period_id uuid REFERENCES assessment_periods(id) ON DELETE CASCADE;
UPDATE learning_group_journal j SET period_id = p.period_id
FROM learning_group_set_periods p WHERE p.set_id = j.set_id;
ALTER TABLE learning_group_journal
    ALTER COLUMN period_id SET NOT NULL,
    DROP COLUMN set_id;
CREATE INDEX learning_group_journal_period_idx ON learning_group_journal (period_id, at DESC);

ALTER TABLE learning_group_members
    DROP COLUMN set_id,      -- takes its unique key along
    DROP CONSTRAINT learning_group_members_period_id_fkey,
    ADD CONSTRAINT learning_group_members_period_id_fkey
        FOREIGN KEY (period_id) REFERENCES assessment_periods(id) ON DELETE CASCADE,
    ADD CONSTRAINT learning_group_members_period_id_user_id_key UNIQUE (period_id, user_id);

ALTER TABLE learning_groups
    ADD COLUMN period_id uuid REFERENCES assessment_periods(id) ON DELETE CASCADE,
    ADD COLUMN confirmed boolean NOT NULL DEFAULT false,
    ADD COLUMN formed_at timestamptz NOT NULL DEFAULT now();
UPDATE learning_groups g
SET period_id = p.period_id, confirmed = s.confirmed_at IS NOT NULL, formed_at = s.formed_at
FROM learning_group_sets s JOIN learning_group_set_periods p ON p.set_id = s.id
WHERE s.id = g.set_id;
ALTER TABLE learning_groups
    ALTER COLUMN period_id SET NOT NULL,
    DROP COLUMN set_id,
    ADD CONSTRAINT learning_groups_period_id_group_no_key UNIQUE (period_id, group_no);
CREATE INDEX learning_groups_period_idx ON learning_groups (period_id);

DROP TABLE learning_group_competencies;
DROP TABLE learning_group_set_periods;
DROP TABLE learning_group_sets;
