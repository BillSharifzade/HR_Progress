-- How exactly a work-history row's dates are known. 'month' is what HR picks
-- in the card and what full questionnaire dates are shown as. 'year' marks a
-- period the employee gave only as years («2012–2016»): started_on/ended_on
-- then hold 1 January of those years and the card shows the years alone,
-- rather than a month nobody stated.
ALTER TABLE user_work_experience
    ADD COLUMN date_precision text NOT NULL DEFAULT 'month',
    ADD CONSTRAINT user_work_experience_date_precision_chk
        CHECK (date_precision IN ('month', 'year'));
