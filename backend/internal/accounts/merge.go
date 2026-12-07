package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hrprogress/internal/experience"
)

// Merger finds duplicate cards and merges each into its 1F card.
type Merger struct {
	pool *pgxpool.Pool
}

func NewMerger(pool *pgxpool.Pool) *Merger { return &Merger{pool: pool} }

// Result is one merge.
type Result struct {
	Pair
	Moved      map[string]int // what moved onto the 1F card, by label
	Kept       map[string]int // what stayed on the archived card: the 1F card already had its own
	Filled     []string       // empty card fields of the 1F card filled from the duplicate
	LoginMoved bool           // the person used the duplicate's login; it now opens the 1F card
}

// Failure is a merge that was rolled back.
type Failure struct {
	Pair
	Err string
}

// Report is one run.
type Report struct {
	Merged   []Result
	Failed   []Failure
	Suspects []Suspect
	DryRun   bool
}

// Run finds duplicates and merges them, each pair in its own transaction so
// one failure cannot block the rest. Without commit every merge is performed
// and rolled back, so a dry run reports exactly what a real one would do.
func (m *Merger) Run(ctx context.Context, commit bool) (*Report, error) {
	orphans, keepers, err := m.load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load cards: %w", err)
	}
	refs, err := m.userRefs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list references to users: %w", err)
	}
	pairs, suspects := FindDuplicates(orphans, keepers)
	rep := &Report{Suspects: suspects, DryRun: !commit}
	for _, p := range pairs {
		res, err := m.mergeOne(ctx, refs, p, commit)
		if err != nil {
			rep.Failed = append(rep.Failed, Failure{Pair: p, Err: err.Error()})
			continue
		}
		rep.Merged = append(rep.Merged, *res)
	}
	return rep, nil
}

// load returns the cards without a 1F ID that are in use, and the active 1F
// cards. An inactive 1F card is not a merge target: moving a working person's
// data onto it would make them look dismissed.
func (m *Merger) load(ctx context.Context) (orphans, keepers []Account, err error) {
	rows, err := m.pool.Query(ctx, `
		SELECT u.id, u.full_name, u.username, u.department_id, COALESCE(d.code, ''),
		       COALESCE(u.phone_number, ''), u.one_f_user_id,
		       EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role = 'HR_ADMIN')
		  FROM users u
		  LEFT JOIN departments d ON d.id = u.department_id
		 WHERE u.deleted_at IS NULL AND u.is_active`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Account
		var phone string
		if err := rows.Scan(&a.ID, &a.FullName, &a.Username, &a.DepartmentID, &a.Department,
			&phone, &a.OneFUserID, &a.IsAdmin); err != nil {
			return nil, nil, err
		}
		a.Phone = NormalizePhone(phone)
		if a.OneFUserID != nil {
			keepers = append(keepers, a)
		} else {
			orphans = append(orphans, a)
		}
	}
	return orphans, keepers, rows.Err()
}

// userRef is one foreign-key column pointing at users.id.
type userRef struct{ schema, table, column string }

func (r userRef) key() string { return r.table + "." + r.column }

// userRefs reads every single-column foreign key to users from the catalogue,
// so a table added later is merged too without anyone remembering this file.
// Left out: users itself (merged_into must keep pointing where it points),
// audit_logs (a record of what the duplicate account did, kept as it was),
// and refresh_tokens (the duplicate's sessions are ended instead).
func (m *Merger) userRefs(ctx context.Context) ([]userRef, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT n.nspname, cl.relname, a.attname
		  FROM pg_constraint c
		  JOIN pg_class cl     ON cl.oid = c.conrelid
		  JOIN pg_namespace n  ON n.oid = cl.relnamespace
		  JOIN pg_attribute a  ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
		 WHERE c.contype = 'f' AND c.confrelid = 'users'::regclass AND cardinality(c.conkey) = 1
		   AND cl.relname NOT IN ('users', 'audit_logs', 'refresh_tokens')
		 ORDER BY cl.relname, a.attname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []userRef
	for rows.Next() {
		var r userRef
		if err := rows.Scan(&r.schema, &r.table, &r.column); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// refLabels name, for the history entry, what a reference holds. Columns that
// only record who did something (created_by, granted_by, …) move silently.
var refLabels = map[string]string{
	"user_profile.user_id":                           "цифровой профиль",
	"user_languages.user_id":                         "языки",
	"user_work_experience.user_id":                   "опыт работы",
	"user_survey_answers.user_id":                    "ответы опроса",
	"user_certifications.user_id":                    "сертификаты",
	"user_history.user_id":                           "история",
	"user_roles.user_id":                             "роли",
	"user_cps_profile.user_id":                       "ЦПС",
	"assessment_participants.user_id":                "ассессмент (участие)",
	"assessment_assessees.user_id":                   "ассессмент (участие)",
	"assessment_scores.employee_id":                  "ассессмент (оценки)",
	"assessment_scores.user_id":                      "ассессмент (выставленные оценки)",
	"assessment_consolidated.employee_id":            "ассессмент (итоги)",
	"assessment_assessee_assessors.assessee_user_id": "ассессмент (оценщики)",
	"assessment_assessee_assessors.assessor_user_id": "ассессмент (оценивает других)",
	"learning_group_members.user_id":                 "группы обучения",
}

func (m *Merger) mergeOne(ctx context.Context, refs []userRef, p Pair, commit bool) (*Result, error) {
	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // the dry-run path, and every failure

	res, err := merge(ctx, tx, refs, p)
	if err != nil {
		return nil, err
	}
	if commit {
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit: %w", err)
		}
	}
	return res, nil
}

func merge(ctx context.Context, tx pgx.Tx, refs []userRef, p Pair) (*Result, error) {
	dup, keep := p.Dup.ID, p.Keep.ID
	res := &Result{Pair: p, Moved: map[string]int{}, Kept: map[string]int{}}

	// Both cards must still be what detection saw: a concurrent edit (or a
	// sync that just gave the duplicate a 1F ID) calls the merge off.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id IN ($1, $2) FOR UPDATE`, dup, keep); err != nil {
		return nil, fmt.Errorf("lock cards: %w", err)
	}
	var live bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND deleted_at IS NULL AND one_f_user_id IS NULL)
		   AND EXISTS (SELECT 1 FROM users WHERE id = $2 AND deleted_at IS NULL AND one_f_user_id IS NOT NULL)`,
		dup, keep).Scan(&live); err != nil {
		return nil, fmt.Errorf("check cards: %w", err)
	}
	if !live {
		return nil, errors.New("карточки изменились после проверки — объединение отменено")
	}

	// Which login does the person actually use? A card whose password was
	// changed, or that ever opened a session, is in use.
	used := func(id uuid.UUID) (bool, error) {
		var u bool
		err := tx.QueryRow(ctx, `
			SELECT NOT must_change_password OR EXISTS (SELECT 1 FROM refresh_tokens t WHERE t.user_id = u.id)
			  FROM users u WHERE u.id = $1`, id).Scan(&u)
		return u, err
	}
	dupUsed, err := used(dup)
	if err != nil {
		return nil, err
	}
	keepUsed, err := used(keep)
	if err != nil {
		return nil, err
	}

	// Archive the duplicate first: its username, email and personnel number
	// leave the live unique indexes, so the 1F card can take them over.
	if _, err := tx.Exec(ctx, `DELETE FROM refresh_tokens WHERE user_id = $1`, dup); err != nil {
		return nil, fmt.Errorf("end sessions: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET deleted_at = now(), is_active = false, deactivated_at = now(),
		       deactivation_source = 'merge', merged_into = $2
		 WHERE id = $1`, dup, keep); err != nil {
		return nil, fmt.Errorf("archive duplicate: %w", err)
	}

	filled, err := fillFields(ctx, tx, keep, dup)
	if err != nil {
		return nil, err
	}
	res.Filled = filled

	if dupUsed && !keepUsed {
		if _, err := tx.Exec(ctx, `
			UPDATE users k SET username = d.username, password_hash = d.password_hash,
			       must_change_password = d.must_change_password
			  FROM users d WHERE k.id = $1 AND d.id = $2`, keep, dup); err != nil {
			return nil, fmt.Errorf("move login: %w", err)
		}
		res.LoginMoved = true
	}

	for _, r := range refs {
		moved, kept, err := moveRef(ctx, tx, r, dup, keep)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.key(), err)
		}
		if label, ok := refLabels[r.key()]; ok {
			if moved > 0 {
				res.Moved[label] += moved
			}
			if kept > 0 {
				res.Kept[label] += kept
			}
		} else if kept > 0 {
			res.Kept[r.key()] += kept
		}
	}

	// The merged card's work history joins the keeper's: keep it newest first.
	if res.Moved[refLabels["user_work_experience.user_id"]] > 0 {
		if err := experience.Resort(ctx, tx, keep, false); err != nil {
			return nil, err
		}
	}

	meta, _ := json.Marshal(map[string]string{
		"merged_user_id": dup.String(), "merged_username": p.Dup.Username,
		"merged_full_name": p.Dup.FullName, "basis": string(p.Basis),
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_history (user_id, event_kind, event_date, title, description, meta, source)
		VALUES ($1, 'OTHER', current_date, 'Объединены учётные записи', $2, $3, 'merge')`,
		keep, res.Description(), meta); err != nil {
		return nil, fmt.Errorf("history: %w", err)
	}
	return res, nil
}

// cardFields are the duplicate's fields worth keeping when the 1F card has
// none. The name and the placement are 1F's and are never taken.
var cardFields = []struct{ col, label string }{
	{"hobbies", "хобби"},
	{"birth_date", "дата рождения"},
	{"phone_number", "телефон"},
	{"email", "email"},
	{"specialization", "специализация"},
	{"telegram_id", "Telegram"},
	{"personnel_number", "табельный номер"},
	{"grade_id", "грейд"},
}

func fillFields(ctx context.Context, tx pgx.Tx, keep, dup uuid.UUID) ([]string, error) {
	var filled []string
	for _, f := range cardFields {
		// email and personnel_number are unique among live cards: take the
		// duplicate's only if nobody else holds it.
		guard := ""
		switch f.col {
		case "email":
			guard = ` AND NOT EXISTS (SELECT 1 FROM users x WHERE x.deleted_at IS NULL AND x.id <> k.id
			                          AND lower(x.email) = lower(d.email))`
		case "personnel_number":
			guard = ` AND NOT EXISTS (SELECT 1 FROM users x WHERE x.deleted_at IS NULL AND x.id <> k.id
			                          AND x.personnel_number = d.personnel_number)`
		}
		col := pgx.Identifier{f.col}.Sanitize()
		tag, err := tx.Exec(ctx, `
			UPDATE users k SET `+col+` = d.`+col+`
			  FROM users d
			 WHERE k.id = $1 AND d.id = $2 AND k.`+col+` IS NULL AND d.`+col+` IS NOT NULL`+guard,
			keep, dup)
		if err != nil {
			return nil, fmt.Errorf("fill %s: %w", f.col, err)
		}
		if tag.RowsAffected() > 0 {
			filled = append(filled, f.label)
		}
	}
	return filled, nil
}

// moveRef points one reference column from the duplicate to the 1F card. A
// row that would collide with one the 1F card already has (its own profile,
// the same language twice) stays on the archived duplicate rather than being
// overwritten or deleted: nothing is lost, and it is reported.
func moveRef(ctx context.Context, tx pgx.Tx, r userRef, dup, keep uuid.UUID) (moved, kept int, err error) {
	table := pgx.Identifier{r.schema, r.table}.Sanitize()
	col := pgx.Identifier{r.column}.Sanitize()

	sp, err := tx.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	tag, err := sp.Exec(ctx, `UPDATE `+table+` SET `+col+` = $1 WHERE `+col+` = $2`, keep, dup)
	if err == nil {
		return int(tag.RowsAffected()), 0, sp.Commit(ctx)
	}
	_ = sp.Rollback(ctx)
	if !isUniqueViolation(err) {
		return 0, 0, err
	}

	// Some rows collide: go one by one.
	rows, err := tx.Query(ctx, `SELECT ctid::text FROM `+table+` WHERE `+col+` = $1`, dup)
	if err != nil {
		return 0, 0, err
	}
	ctids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, 0, err
	}
	for _, ctid := range ctids {
		sp, err := tx.Begin(ctx)
		if err != nil {
			return moved, kept, err
		}
		_, err = sp.Exec(ctx, `UPDATE `+table+` SET `+col+` = $1 WHERE ctid = $2::tid`, keep, ctid)
		switch {
		case err == nil:
			if err := sp.Commit(ctx); err != nil {
				return moved, kept, err
			}
			moved++
		case isUniqueViolation(err):
			_ = sp.Rollback(ctx)
			kept++
		default:
			_ = sp.Rollback(ctx)
			return moved, kept, err
		}
	}
	return moved, kept, nil
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// Description is the text of the history entry on the surviving card.
func (r Result) Description() string {
	lines := []string{fmt.Sprintf("Карточка «%s» (логин %s), созданная вне 1Ф, объединена с этой записью 1Ф.",
		r.Dup.FullName, r.Dup.Username)}
	switch r.Basis {
	case BasisPhone:
		lines = append(lines, "Основание: совпадает номер телефона.")
	case BasisName:
		lines = append(lines, fmt.Sprintf("Основание: ФИО совпадает на %.0f%%, тот же департамент (%s).",
			r.Score*100, orDash(r.Keep.Department)))
	}
	if s := countList(r.Moved); s != "" {
		lines = append(lines, "Перенесено: "+s+".")
	}
	if len(r.Filled) > 0 {
		lines = append(lines, "Заполнено из объединённой карточки: "+strings.Join(r.Filled, ", ")+".")
	}
	if r.LoginMoved {
		lines = append(lines, fmt.Sprintf("Сотрудник входил под логином %s — логин и пароль теперь открывают эту карточку.", r.Dup.Username))
	}
	if s := countList(r.Kept); s != "" {
		lines = append(lines, "Осталось на архивной карточке (здесь уже было своё): "+s+".")
	}
	return strings.Join(lines, "\n")
}

func countList(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s (%d)", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// String is the report printed by cmd/mergeaccounts.
func (rep Report) String() string {
	var b strings.Builder
	mode := "COMMIT"
	if rep.DryRun {
		mode = "DRY RUN — nothing written"
	}
	fmt.Fprintf(&b, "\n=== Duplicate cards (%s) ===\n", mode)
	fmt.Fprintf(&b, "merged   : %d\nfailed   : %d\nsuspects : %d (not merged, need a human)\n",
		len(rep.Merged), len(rep.Failed), len(rep.Suspects))
	for _, r := range rep.Merged {
		fmt.Fprintf(&b, "\n  %s (%s, %s)  →  %s (1F %d)\n", r.Dup.FullName, r.Dup.Username, orDash(r.Dup.Department),
			r.Keep.FullName, deref(r.Keep.OneFUserID))
		for _, l := range strings.Split(r.Description(), "\n")[1:] {
			fmt.Fprintf(&b, "      %s\n", l)
		}
	}
	for _, f := range rep.Failed {
		fmt.Fprintf(&b, "\n  FAILED %s → %s: %s\n", f.Dup.FullName, f.Keep.FullName, f.Err)
	}
	if len(rep.Suspects) > 0 {
		b.WriteString("\n--- suspects ---\n")
		for _, s := range rep.Suspects {
			fmt.Fprintf(&b, "  %s (%s, %s): %s\n", s.Dup.FullName, s.Dup.Username, orDash(s.Dup.Department), s.Reason)
		}
	}
	return b.String()
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
