-- Work history is now kept newest first (internal/experience), and
-- re-sorting rewrites sort_order, which fires the updated_at trigger. The
-- questionnaire importer can therefore no longer read "updated after it was
-- created" as "HR edited this row"; it goes by source alone, and an HR edit
-- has marked the row 'manual' since 2026-12-07. Rows HR edited before that
-- still say 'form' — mark them now so a re-import keeps leaving them alone.
UPDATE user_work_experience
   SET source = 'manual'
 WHERE source = 'form'
   AND updated_at > created_at + interval '1 second';
