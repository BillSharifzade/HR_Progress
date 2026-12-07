-- 0018: employee lifecycle from 1F, sync diagnostics, automatic movement history.
--
-- Three things the 01.12.2026 review with ДЧР asked for, all of which need the
-- database to remember something it currently forgets:
--
--   1. «История уволенных сохраняется, карточки становятся неактивными».
--      1F carries no status field — a dismissed employee simply stops
--      appearing in the feed. The sync now deactivates such cards, and must
--      be able to tell its own deactivations apart from HR's: a card HR
--      switched off by hand must not be switched back on just because the
--      person is still listed in 1F, and a card the sync switched off must
--      come back if the person reappears.
--   2. Reconcile failures were only visible in container logs while the run
--      reported «Успешно». Each run now keeps its per-person issues.
--   3. FR-TP5: the movement history must record every change of department,
--      section, grade and position with its date and the old and new value.
--      A trigger does it, so the 1F sync and a manual edit of the card are
--      covered by the same rule and neither can forget to write the entry.

-- ------------------------------------------------------------ users ---
ALTER TABLE users
    ADD COLUMN deactivated_at      timestamptz,
    ADD COLUMN deactivation_source text;

ALTER TABLE users
    ADD CONSTRAINT users_deactivation_source_chk
        CHECK (deactivation_source IS NULL OR deactivation_source IN ('manual', 'onef'));

-- Cards that are inactive today were all switched off by a person.
UPDATE users
   SET deactivation_source = 'manual',
       deactivated_at      = updated_at
 WHERE NOT is_active AND deleted_at IS NULL;

-- ------------------------------------------------------ sync runs ---
ALTER TABLE onef_sync_runs
    ADD COLUMN deactivated_count integer NOT NULL DEFAULT 0,
    ADD COLUMN reactivated_count integer NOT NULL DEFAULT 0,
    -- [{one_f_user_id, full_name, kind, message}] — see onef.Issue
    ADD COLUMN issues            jsonb   NOT NULL DEFAULT '[]'::jsonb;

-- ------------------------------------------------- movement history ---
ALTER TABLE user_history
    ADD COLUMN source text NOT NULL DEFAULT 'manual';

ALTER TABLE user_history
    ADD CONSTRAINT user_history_source_chk
        CHECK (source IN ('manual', 'onef', 'card', 'cps'));

-- Compares positions the way a person reads them. 1F has spelled the same
-- title with a Latin "c" ("Главный cпециалист") and with doubled spaces; a fix
-- of the typo upstream must not look like a change of job.
CREATE FUNCTION hrp_norm_position(p text) RETURNS text
    LANGUAGE sql IMMUTABLE AS $$
    SELECT NULLIF(translate(lower(regexp_replace(btrim(COALESCE(p, '')), '\s+', ' ', 'g')),
                            'aceopxy', 'асеорху'), '')
$$;

-- Writes one user_history row per UPDATE that moves a person. Only a change
-- FROM a known value counts: filling an empty department or a first grade is
-- the card being completed, not a movement.
--
-- Session settings steer it:
--   hrprogress.change_source = 'onef'  → entry is attributed to the 1F sync
--   hrprogress.actor_id      = <uuid>  → stored as created_by
--   hrprogress.skip_movement_history = 'on' → org-structure migrations that
--       re-point users from a merged unit to its survivor, which is not a move.
CREATE FUNCTION users_record_movement() RETURNS trigger
    LANGUAGE plpgsql AS $$
DECLARE
    src        text := COALESCE(NULLIF(current_setting('hrprogress.change_source', true), ''), 'card');
    actor_txt  text := NULLIF(current_setting('hrprogress.actor_id', true), '');
    actor      uuid;
    old_dept   text; new_dept  text;
    old_sec    text; new_sec   text;
    old_grade  text; new_grade text;
    old_lvl    int;  new_lvl   int;
    dept_moved boolean := false;
    sec_moved  boolean := false;
    grade_up   boolean := false;
    changes    text[]  := '{}';
    kind       history_event_kind;
    label      text;
    target     text;
BEGIN
    IF current_setting('hrprogress.skip_movement_history', true) = 'on' THEN
        RETURN NEW;
    END IF;
    IF NEW.deleted_at IS NOT NULL THEN
        RETURN NEW;
    END IF;
    IF src NOT IN ('manual', 'onef', 'card', 'cps') THEN
        src := 'card';
    END IF;
    BEGIN
        actor := actor_txt::uuid;
    EXCEPTION WHEN others THEN
        actor := NULL;
    END;

    SELECT name INTO old_dept FROM departments WHERE id = OLD.department_id;
    SELECT name INTO new_dept FROM departments WHERE id = NEW.department_id;
    SELECT name INTO old_sec  FROM sections    WHERE id = OLD.section_id;
    SELECT name INTO new_sec  FROM sections    WHERE id = NEW.section_id;
    SELECT name, level INTO old_grade, old_lvl FROM grades WHERE id = OLD.grade_id;
    SELECT name, level INTO new_grade, new_lvl FROM grades WHERE id = NEW.grade_id;

    IF OLD.department_id IS NOT NULL AND OLD.department_id IS DISTINCT FROM NEW.department_id THEN
        dept_moved := true;
        changes := changes || format('Департамент: %s → %s', old_dept, COALESCE(new_dept, '—'));
    END IF;
    IF OLD.section_id IS NOT NULL AND OLD.section_id IS DISTINCT FROM NEW.section_id THEN
        sec_moved := true;
        changes := changes || format('Отдел: %s → %s', old_sec, COALESCE(new_sec, '—'));
    END IF;
    IF OLD.grade_id IS NOT NULL AND OLD.grade_id IS DISTINCT FROM NEW.grade_id THEN
        grade_up := COALESCE(new_lvl > old_lvl, false);
        changes := changes || format('Грейд: %s → %s', old_grade, COALESCE(new_grade, '—'));
    END IF;
    IF hrp_norm_position(OLD.position) IS NOT NULL
       AND hrp_norm_position(OLD.position) IS DISTINCT FROM hrp_norm_position(NEW.position) THEN
        changes := changes || format('Должность: %s → %s',
                                     btrim(OLD.position), COALESCE(NULLIF(btrim(NEW.position), ''), '—'));
    END IF;

    IF cardinality(changes) = 0 THEN
        RETURN NEW;
    END IF;

    IF dept_moved OR sec_moved THEN
        kind := 'TRANSFERRED'; label := 'Перевод';
        target := COALESCE(new_sec, new_dept);
    ELSIF grade_up THEN
        kind := 'PROMOTED'; label := 'Повышение';
        target := new_grade;
    ELSE
        kind := 'OTHER'; label := 'Изменение назначения';
        target := COALESCE(NULLIF(btrim(NEW.position), ''), new_grade);
    END IF;

    INSERT INTO user_history (user_id, event_kind, event_date, title, description, meta, created_by, source)
    VALUES (
        NEW.id, kind, CURRENT_DATE,
        left(CASE WHEN target IS NULL THEN label ELSE label || ': ' || target END, 500),
        array_to_string(changes, E'\n')
            || E'\n' || CASE src WHEN 'onef' THEN 'Источник: синхронизация с 1Ф'
                                 ELSE 'Источник: изменение карточки сотрудника' END,
        jsonb_strip_nulls(jsonb_build_object(
            'department_id',   NEW.department_id,
            'department_name', new_dept,
            'section_id',      NEW.section_id,
            'section_name',    new_sec,
            'grade_id',        NEW.grade_id,
            'grade_name',      new_grade,
            'position_name',   NULLIF(btrim(NEW.position), ''))),
        actor,
        src
    );
    RETURN NEW;
END;
$$;

CREATE TRIGGER users_record_movement
    AFTER UPDATE OF department_id, section_id, grade_id, position ON users
    FOR EACH ROW
    WHEN (OLD.department_id IS DISTINCT FROM NEW.department_id
       OR OLD.section_id    IS DISTINCT FROM NEW.section_id
       OR OLD.grade_id      IS DISTINCT FROM NEW.grade_id
       OR OLD.position      IS DISTINCT FROM NEW.position)
    EXECUTE FUNCTION users_record_movement();
