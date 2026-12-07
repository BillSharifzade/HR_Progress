-- 0019: one mark per evaluator PER ROLE.
--
-- assessment_scores was unique on (period, employee, competency, user_id), so
-- a person holding two roles in a campaign — an assessor who is also the head
-- of the assessee's section, say — could keep only one mark per cell: saving
-- the second overwrote the first row's role and value, and the first role's
-- column went blank. The same collision hit HR entering marks on behalf of
-- several evaluators (Рук. отдела / Рук. дпт / Ассессор / Рук. ДЧР) when
-- recording an offline assessment.
DROP INDEX IF EXISTS assessment_scores_pwcu_uniq;

CREATE UNIQUE INDEX assessment_scores_pwcur_uniq
    ON assessment_scores (period_id, employee_id, competency_id, user_id, assessor_role)
    WHERE user_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS assessment_scores_cell_idx
    ON assessment_scores (period_id, employee_id, competency_id);

-- The consolidated row keeps how its mark was made, so every reader — «Мои
-- результаты», the worker's profile, the matrix, campaign results — shows the
-- same voices and the same divergence flag instead of re-deriving them each
-- its own way. Rows are recomputed by the API at start-up (competency.RecomputeAll).
ALTER TABLE assessment_consolidated
    ADD COLUMN IF NOT EXISTS voices    jsonb   NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS divergent boolean NOT NULL DEFAULT false;
