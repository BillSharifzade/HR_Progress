ALTER TABLE assessment_consolidated
    DROP COLUMN IF EXISTS divergent,
    DROP COLUMN IF EXISTS voices;

DROP INDEX IF EXISTS assessment_scores_cell_idx;
DROP INDEX IF EXISTS assessment_scores_pwcur_uniq;

-- Restoring the old key fails if anyone now holds two roles' marks in one
-- cell; keep the most recent row per (period, employee, competency, user).
DELETE FROM assessment_scores a
 USING assessment_scores b
 WHERE a.user_id IS NOT NULL
   AND a.period_id = b.period_id AND a.employee_id = b.employee_id
   AND a.competency_id = b.competency_id AND a.user_id = b.user_id
   AND (a.updated_at, a.id) < (b.updated_at, b.id);

CREATE UNIQUE INDEX assessment_scores_pwcu_uniq
    ON assessment_scores (period_id, employee_id, competency_id, user_id)
    WHERE user_id IS NOT NULL;
