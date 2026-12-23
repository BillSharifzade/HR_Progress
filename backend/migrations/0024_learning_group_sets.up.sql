-- Learning groups across campaigns. A campaign is one department's round, but
-- the head office trains together, so groups are formed from several campaigns
-- at once. They now belong to a set («набор групп») that names its campaigns.

CREATE TABLE learning_group_sets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title        text NOT NULL,
    group_size   integer NOT NULL DEFAULT 12 CHECK (group_size >= 1),
    formed_at    timestamptz NOT NULL DEFAULT now(),
    confirmed_at timestamptz,
    confirmed_by uuid REFERENCES users(id),
    created_by   uuid REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- A campaign is in at most one set, so nobody lands in two groups of a round.
-- No cascade from the campaign: one that groups were formed from cannot be
-- deleted under them.
CREATE TABLE learning_group_set_periods (
    set_id    uuid NOT NULL REFERENCES learning_group_sets(id) ON DELETE CASCADE,
    period_id uuid NOT NULL REFERENCES assessment_periods(id),
    PRIMARY KEY (set_id, period_id),
    UNIQUE (period_id)
);

-- What a group scored per competency when it was formed (ТЗ FR-AS13, item 5).
CREATE TABLE learning_group_competencies (
    group_id      uuid NOT NULL REFERENCES learning_groups(id) ON DELETE CASCADE,
    competency_id uuid NOT NULL REFERENCES competencies(id),
    avg_score     numeric(4,2) NOT NULL,
    min_score     numeric(4,2) NOT NULL,
    max_score     numeric(4,2) NOT NULL,
    PRIMARY KEY (group_id, competency_id)
);

-- Groups HR confirmed become a set of that one campaign. The set takes the
-- campaign's id: it is free in the new table and makes the mapping plain.
INSERT INTO learning_group_sets (id, title, group_size, formed_at, confirmed_at, confirmed_by, created_at)
SELECT p.id, p.title, p.group_size, g.formed_at, COALESCE(j.at, g.formed_at), j.actor_id, g.formed_at
FROM assessment_periods p
JOIN (SELECT period_id, max(formed_at) AS formed_at
      FROM learning_groups GROUP BY period_id HAVING bool_and(confirmed)) g ON g.period_id = p.id
LEFT JOIN LATERAL (
    SELECT at, actor_id FROM learning_group_journal
    WHERE period_id = p.id AND action = 'confirm_groups' ORDER BY at DESC LIMIT 1) j ON true;

INSERT INTO learning_group_set_periods (set_id, period_id) SELECT id, id FROM learning_group_sets;

-- Unconfirmed groups were a preview that can be formed again: they go, with
-- their journal.
DELETE FROM learning_groups        WHERE period_id NOT IN (SELECT id FROM learning_group_sets);
DELETE FROM learning_group_journal WHERE period_id NOT IN (SELECT id FROM learning_group_sets);

INSERT INTO learning_group_competencies (group_id, competency_id, avg_score, min_score, max_score)
SELECT m.group_id, s.competency_id, avg(s.score), min(s.score), max(s.score)
FROM learning_group_members m
JOIN assessment_scores s ON s.period_id = m.period_id AND s.employee_id = m.user_id
WHERE s.assessor_role = 'ASSESSOR' AND s.score IS NOT NULL
GROUP BY m.group_id, s.competency_id;

ALTER TABLE learning_groups ADD COLUMN set_id uuid REFERENCES learning_group_sets(id) ON DELETE CASCADE;
UPDATE learning_groups SET set_id = period_id;
ALTER TABLE learning_groups
    ALTER COLUMN set_id SET NOT NULL,
    DROP COLUMN period_id,   -- takes its unique key and index along
    DROP COLUMN confirmed,
    DROP COLUMN formed_at,
    ADD CONSTRAINT learning_groups_set_no_key UNIQUE (set_id, group_no);

-- period_id stays on the member: the campaign their mean came from.
ALTER TABLE learning_group_members ADD COLUMN set_id uuid REFERENCES learning_group_sets(id) ON DELETE CASCADE;
UPDATE learning_group_members SET set_id = period_id;
ALTER TABLE learning_group_members
    ALTER COLUMN set_id SET NOT NULL,
    DROP CONSTRAINT learning_group_members_period_id_user_id_key,
    DROP CONSTRAINT learning_group_members_period_id_fkey,
    ADD CONSTRAINT learning_group_members_period_id_fkey
        FOREIGN KEY (period_id) REFERENCES assessment_periods(id),
    ADD CONSTRAINT learning_group_members_set_user_key UNIQUE (set_id, user_id);

ALTER TABLE learning_group_journal ADD COLUMN set_id uuid REFERENCES learning_group_sets(id) ON DELETE CASCADE;
UPDATE learning_group_journal SET set_id = period_id;
ALTER TABLE learning_group_journal
    ALTER COLUMN set_id SET NOT NULL,
    DROP COLUMN period_id;
CREATE INDEX learning_group_journal_set_idx ON learning_group_journal (set_id, at DESC);
