-- 0020: the approved ЦПС (цифровой профиль сотрудника) block of the profile.
--
-- ДЧР approves one ЦПС workbook per department, one sheet per employee. Most
-- of a sheet repeats what the platform already holds (questionnaire answers,
-- 1F placement) and is written back into those tables by the importer; this
-- table keeps the four blocks that exist nowhere else: the approved
-- strengths, areas to develop, work artifacts and development notes.
--
-- The ЦПС file is the master for these texts: a newer approved file replaces
-- them, which is why there is no per-field "edited by HR" tracking here.
-- Weaknesses are evaluative, so reads are limited in the API to HR and the
-- employee's management chain.
CREATE TABLE user_cps_profile (
    user_id           uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    strengths         text,
    weaknesses        text,
    artifacts         text,
    development_notes text,
    -- the date in the approved file's name, e.g. ЦПС_ФЭД_27.08.2026.xlsx
    approved_on       date        NOT NULL,
    source_file       text        NOT NULL,
    imported_at       timestamptz NOT NULL DEFAULT now()
);
