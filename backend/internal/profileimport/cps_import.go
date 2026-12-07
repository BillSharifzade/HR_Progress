package profileimport

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SourceCPS marks rows written from the approved ЦПС.
const SourceCPS = "cps"

// CPSImporter writes approved ЦПС sheets into the platform:
//
//   - the movement history → user_history (source 'cps'), replacing the
//     previous ЦПС entries of that person; an entry already in the history
//     with the same kind and date (entered by HR, recorded by the sync) is
//     not duplicated;
//   - strengths, areas to develop, artifacts, development notes →
//     user_cps_profile;
//   - the questionnaire fields ДЧР reviewed (career goal, expertise, …) →
//     user_profile, user_survey_answers and users.hobbies, but only where the
//     platform's value is not newer than the file, and never blanking a value
//     because the ЦПС cell is empty.
//
// Placement (department, grade, position, hire date), languages and prior
// experience are not taken: 1F and the questionnaire importer own them, and
// the ЦПС only repeats what the platform exported.
type CPSImporter struct {
	pool *pgxpool.Pool
}

func NewCPSImporter(pool *pgxpool.Pool) *CPSImporter { return &CPSImporter{pool: pool} }

// CPSOutcome is what happened to one sheet.
type CPSOutcome struct {
	File, Department, Sheet, FullName string
	UserID                            uuid.UUID
	MatchName                         string
	MatchedBy                         string // "1F ID", "логин", "ФИО"
	// LooksLike names a 1F employee whose name nearly matches, when the
	// sheet went to an account without a 1F ID: possibly one person with two
	// accounts (the questionnaire import created one for a misspelt name).
	LooksLike  string
	Problem    string // why nothing was written
	Candidates []Candidate

	Events          int
	DuplicateEvents int
	DateProblems    []string
	BlockWritten    bool
	ProfileChanged  []string // labels of updated fields
	ProfileKept     bool     // user_profile edited in the platform after the file
	AnswersKept     int      // survey answers edited in the platform after the file
	HobbiesChanged  bool
}

// CPSReport summarises a run; its String is what gets reviewed before -commit.
type CPSReport struct {
	Outcomes []CPSOutcome
	Files    []CPSWorkbook
	DryRun   bool
}

type cpsPerson struct {
	ID       uuid.UUID
	FullName string
	HasOneF  bool
}

type cpsIndex struct {
	byOneF   map[int64]cpsPerson
	byLogin  map[string]cpsPerson
	all      []Employee
	withOneF []Employee
	byID     map[uuid.UUID]cpsPerson
}

func (im *CPSImporter) loadPeople(ctx context.Context) (*cpsIndex, error) {
	idx := &cpsIndex{byOneF: map[int64]cpsPerson{}, byLogin: map[string]cpsPerson{}, byID: map[uuid.UUID]cpsPerson{}}
	rows, err := im.pool.Query(ctx, `
		SELECT id, full_name, COALESCE(username, ''), one_f_user_id
		  FROM users WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p cpsPerson
		var login string
		var oneF *int64
		if err := rows.Scan(&p.ID, &p.FullName, &login, &oneF); err != nil {
			rows.Close()
			return nil, err
		}
		if oneF != nil {
			p.HasOneF = true
			idx.byOneF[*oneF] = p
			idx.withOneF = append(idx.withOneF, Employee{ID: p.ID, FullName: p.FullName})
		}
		if login != "" {
			idx.byLogin[strings.ToLower(login)] = p
		}
		idx.byID[p.ID] = p
		idx.all = append(idx.all, Employee{ID: p.ID, FullName: p.FullName})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// A card merged into its 1F card (internal/accounts) is archived, but the
	// ЦПС may still carry its login: that login means the card it became.
	// Followed to the end of the chain; a live card's own login wins.
	merged, err := im.pool.Query(ctx, `
		WITH RECURSIVE chain AS (
		  SELECT id AS start, username, merged_into AS cur, 1 AS depth
		    FROM users WHERE deleted_at IS NOT NULL AND merged_into IS NOT NULL
		  UNION ALL
		  SELECT c.start, c.username, u.merged_into, c.depth + 1
		    FROM chain c JOIN users u ON u.id = c.cur
		   WHERE u.merged_into IS NOT NULL AND c.depth < 10)
		SELECT DISTINCT ON (start) username, cur FROM chain ORDER BY start, depth DESC`)
	if err != nil {
		return nil, err
	}
	defer merged.Close()
	for merged.Next() {
		var login string
		var to uuid.UUID
		if err := merged.Scan(&login, &to); err != nil {
			return nil, err
		}
		key := strings.ToLower(login)
		if _, taken := idx.byLogin[key]; !taken {
			if p, ok := idx.byID[to]; ok {
				idx.byLogin[key] = p
			}
		}
	}
	return idx, merged.Err()
}

// resolve finds the employee a sheet describes: by 1F ID, then by login —
// both stable identifiers the export carried — and only then by name.
func (idx *cpsIndex) resolve(s CPSSheet, out *CPSOutcome) bool {
	if !idx.resolveID(s, out) {
		return false
	}
	if p := idx.byID[out.UserID]; !p.HasOneF {
		if m := MatchName(p.FullName, idx.withOneF); len(m.Candidates) > 0 && m.Candidates[0].Score >= 0.85 {
			out.LooksLike = m.Candidates[0].FullName
		}
	}
	return true
}

func (idx *cpsIndex) resolveID(s CPSSheet, out *CPSOutcome) bool {
	var by1F, byLogin *cpsPerson
	if n, err := strconv.ParseInt(strings.TrimSpace(s.Fields["1F ID"]), 10, 64); err == nil {
		if p, ok := idx.byOneF[n]; ok {
			by1F = &p
		}
	}
	if p, ok := idx.byLogin[strings.ToLower(strings.TrimSpace(s.Fields["Логин"]))]; ok {
		byLogin = &p
	}
	switch {
	case by1F != nil && byLogin != nil && by1F.ID != byLogin.ID:
		out.Problem = fmt.Sprintf("1F ID указывает на «%s», а логин — на «%s»", by1F.FullName, byLogin.FullName)
		return false
	case by1F != nil:
		out.UserID, out.MatchName, out.MatchedBy = by1F.ID, by1F.FullName, "1F ID"
		return true
	case byLogin != nil:
		out.UserID, out.MatchName, out.MatchedBy = byLogin.ID, byLogin.FullName, "логин"
		return true
	}
	if e, ok := FindByFullName(idx.all, out.FullName); ok {
		out.UserID, out.MatchName, out.MatchedBy = e.ID, e.FullName, "ФИО"
		return true
	}
	m := MatchName(out.FullName, idx.all)
	if m.Status == MatchExact || m.Status == MatchPartial {
		out.UserID, out.MatchName, out.MatchedBy = m.UserID, idx.byID[m.UserID].FullName, "ФИО"
		return true
	}
	out.Problem = "не найден в платформе"
	out.Candidates = m.Candidates
	return false
}

// Run matches every sheet and, unless dryRun, writes everything in one
// transaction. A dry run performs the same writes and rolls them back, so its
// counts are the real ones.
func (im *CPSImporter) Run(ctx context.Context, f *CPSFile, dryRun bool) (*CPSReport, error) {
	idx, err := im.loadPeople(ctx)
	if err != nil {
		return nil, fmt.Errorf("load employees: %w", err)
	}
	rep := &CPSReport{Files: f.Files, DryRun: dryRun}

	type job struct {
		wb    CPSWorkbook
		sheet CPSSheet
		out   int // index into rep.Outcomes
	}
	chosen := map[uuid.UUID]job{}
	for _, wb := range f.Files {
		if _, err := time.Parse("2006-01-02", wb.ApprovedOn); err != nil {
			return nil, fmt.Errorf("%s: approved_on %q: %w", wb.File, wb.ApprovedOn, err)
		}
		for _, s := range wb.Sheets {
			name := strings.TrimSpace(s.Fields["ФИО"])
			if name == "" {
				name = s.Sheet
			}
			out := CPSOutcome{File: wb.File, Department: wb.Department, Sheet: s.Sheet, FullName: name}
			if !idx.resolve(s, &out) {
				rep.Outcomes = append(rep.Outcomes, out)
				continue
			}
			rep.Outcomes = append(rep.Outcomes, out)
			cur := job{wb: wb, sheet: s, out: len(rep.Outcomes) - 1}
			// One person, two sheets (listed by two departments): the later
			// approved file wins.
			if prev, ok := chosen[out.UserID]; ok {
				older, newer := prev, cur
				if cur.wb.ApprovedOn < prev.wb.ApprovedOn {
					older, newer = cur, prev
				}
				rep.Outcomes[older.out].Problem = "этот же сотрудник есть в " + newer.wb.File + " — взят он"
				chosen[out.UserID] = newer
				continue
			}
			chosen[out.UserID] = cur
		}
	}

	tx, err := im.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback is the dry-run path

	// Deterministic order, so two runs produce the same report.
	jobs := make([]job, 0, len(chosen))
	for _, j := range chosen {
		jobs = append(jobs, j)
	}
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].out < jobs[b].out })
	for _, j := range jobs {
		out := &rep.Outcomes[j.out]
		if err := writeCPSSheet(ctx, tx, j.wb, j.sheet, out); err != nil {
			return nil, fmt.Errorf("%s / %s: %w", j.wb.File, j.sheet.Sheet, err)
		}
	}
	if dryRun {
		return rep, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return rep, nil
}

// cpsProfileFields are the questionnaire answers a ЦПС sheet repeats, with
// ДЧР's corrections, mapped to user_profile.
var cpsProfileFields = []struct {
	Label, Column string
	List          bool
}{
	{"Основное образование", "education_levels", true},
	{"Учебное заведение", "institution", false},
	{"Специальность", "specialty", false},
	{"Карьерная цель", "career_goal", false},
	{"Желаемое направление развития", "development_directions", true},
	{"Готовность сменить подразделение", "mobility_readiness", false},
	{"Готовность к релокации", "relocation_readiness", false},
	{"Готовность участвовать в проектах", "internal_projects_readiness", false},
	{"Готов проводить обучение", "teaching_readiness", false},
	{"Профессиональные интересы", "professional_interests", true},
	{"Предпочитаемый формат обучения", "learning_formats", true},
	{"Время, готовое уделять развитию", "learning_hours_band", false},
}

// cpsAnswerFields map onto «Результаты опросов».
var cpsAnswerFields = []struct{ Label, Code string }{
	{"Участие в проектах", "notable_projects"},
	{"Направления экспертности", "expertise_areas"},
	{"Темы, по которым консультирует", "colleagues_ask_about"},
	{"Темы внутренних обучений", "teaching_topics"},
}

// sameText compares the way a reader would: case, ё/е and spacing aside.
func sameText(a, b string) bool {
	n := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), " ")), "ё", "е")
	}
	return n(a) == n(b)
}

func writeCPSSheet(ctx context.Context, tx pgx.Tx, wb CPSWorkbook, s CPSSheet, out *CPSOutcome) error {
	approved, _ := time.Parse("2006-01-02", wb.ApprovedOn)
	// The file stands for its whole approval day.
	newerThanFile := approved.AddDate(0, 0, 1)
	uid := out.UserID

	// --- movement history ---
	events, problems := CPSEvents(s.Moves, wb.Department, wb.ApprovedOn)
	out.DateProblems = problems
	if _, err := tx.Exec(ctx, `DELETE FROM user_history WHERE user_id = $1 AND source = $2`, uid, SourceCPS); err != nil {
		return fmt.Errorf("clear history: %w", err)
	}
	for _, e := range events {
		var dup bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM user_history
			                WHERE user_id = $1 AND source <> $2
			                  AND event_kind = $3::history_event_kind AND event_date = $4)`,
			uid, SourceCPS, e.Kind, e.Date).Scan(&dup); err != nil {
			return fmt.Errorf("history duplicate check: %w", err)
		}
		if dup {
			out.DuplicateEvents++
			continue
		}
		meta, err := json.Marshal(e.Meta)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_history (user_id, event_kind, event_date, title, description, meta, source)
			VALUES ($1, $2::history_event_kind, $3, $4, $5, $6, $7)`,
			uid, e.Kind, e.Date, e.Title, e.Description, meta, SourceCPS); err != nil {
			return fmt.Errorf("history %s %s: %w", e.Kind, e.Date.Format("2006-01-02"), err)
		}
		out.Events++
	}

	// --- approved blocks ---
	strengths, weaknesses := CPSBlock(s.Strengths), CPSBlock(s.Weaknesses)
	artifacts, development := CPSBlock(s.Artifacts), CPSBlock(s.Development)
	if strengths+weaknesses+artifacts+development != "" {
		tag, err := tx.Exec(ctx, `
			INSERT INTO user_cps_profile (user_id, strengths, weaknesses, artifacts, development_notes, approved_on, source_file)
			VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), $6, $7)
			ON CONFLICT (user_id) DO UPDATE SET
				strengths         = EXCLUDED.strengths,
				weaknesses        = EXCLUDED.weaknesses,
				artifacts         = EXCLUDED.artifacts,
				development_notes = EXCLUDED.development_notes,
				approved_on       = EXCLUDED.approved_on,
				source_file       = EXCLUDED.source_file,
				imported_at       = now()
			 WHERE user_cps_profile.approved_on <= EXCLUDED.approved_on`,
			uid, strengths, weaknesses, artifacts, development, approved, wb.File)
		if err != nil {
			return fmt.Errorf("cps profile: %w", err)
		}
		out.BlockWritten = tag.RowsAffected() > 0
	} else if _, err := tx.Exec(ctx,
		// The approved file no longer has anything to say: what an older
		// file said is not current either.
		`DELETE FROM user_cps_profile WHERE user_id = $1 AND approved_on <= $2`, uid, approved); err != nil {
		return fmt.Errorf("cps profile: %w", err)
	}

	// --- reviewed questionnaire fields ---
	if err := writeCPSProfileFields(ctx, tx, s, uid, newerThanFile, out); err != nil {
		return err
	}
	for i, a := range cpsAnswerFields {
		v := strings.TrimSpace(s.Fields[a.Label])
		if IsBlankAnswer(v) {
			continue
		}
		var cur, source string
		var updated time.Time
		err := tx.QueryRow(ctx, `
			SELECT answer_text, source, updated_at FROM user_survey_answers
			 WHERE user_id = $1 AND form_key = $2 AND question_code = $3`,
			uid, FormKey, a.Code).Scan(&cur, &source, &updated)
		switch {
		case err == pgx.ErrNoRows:
		case err != nil:
			return fmt.Errorf("answer %s: %w", a.Code, err)
		case platformNewer(source, updated, newerThanFile):
			out.AnswersKept++
			continue
		case sameText(cur, v):
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_survey_answers (user_id, form_key, question_code, question_text, answer_text, position, source)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (user_id, form_key, question_code) DO UPDATE SET
				answer_text = EXCLUDED.answer_text,
				source      = EXCLUDED.source`,
			uid, FormKey, a.Code, questionTextFor(a.Code), v, i, SourceCPS); err != nil {
			return fmt.Errorf("answer %s: %w", a.Code, err)
		}
		out.ProfileChanged = append(out.ProfileChanged, a.Label)
	}

	// Hobbies have no per-field timestamp; the approved file is newer than
	// the questionnaire they came from.
	if v := strings.TrimSpace(s.Fields["Хобби"]); !IsBlankAnswer(v) {
		tag, err := tx.Exec(ctx, `
			UPDATE users SET hobbies = $2
			 WHERE id = $1 AND (hobbies IS NULL
			       OR lower(regexp_replace(btrim(hobbies), '\s+', ' ', 'g')) <> lower(regexp_replace(btrim($2), '\s+', ' ', 'g')))`,
			uid, v)
		if err != nil {
			return fmt.Errorf("hobbies: %w", err)
		}
		if tag.RowsAffected() > 0 {
			out.HobbiesChanged = true
			out.ProfileChanged = append(out.ProfileChanged, "Хобби")
		}
	}
	return nil
}

// platformNewer: the platform's value was written after the approved file by
// someone other than this importer (HR in the UI, the questionnaire import),
// so it wins. A row this importer wrote earlier is still its own to update;
// an HR edit re-marks the row 'manual', which takes it out of that case.
func platformNewer(source string, updated, newerThanFile time.Time) bool {
	return source != SourceCPS && updated.After(newerThanFile)
}

func writeCPSProfileFields(ctx context.Context, tx pgx.Tx, s CPSSheet, uid uuid.UUID, newerThanFile time.Time, out *CPSOutcome) error {
	// Read every mapped column as text (lists joined by U+001F) so one loop
	// can compare them.
	exprs := make([]string, len(cpsProfileFields))
	for i, f := range cpsProfileFields {
		if f.List {
			exprs[i] = "array_to_string(" + f.Column + ", E'\\x1f')"
		} else {
			exprs[i] = f.Column
		}
	}
	cur := make([]*string, len(cpsProfileFields))
	var source string
	var updated time.Time
	dest := []any{&source, &updated}
	for i := range cur {
		dest = append(dest, &cur[i])
	}
	err := tx.QueryRow(ctx, `SELECT source, updated_at, `+strings.Join(exprs, ", ")+
		` FROM user_profile WHERE user_id = $1`, uid).Scan(dest...)
	exists := err == nil
	if err != nil && err != pgx.ErrNoRows {
		return fmt.Errorf("read profile: %w", err)
	}
	if exists && platformNewer(source, updated, newerThanFile) {
		out.ProfileKept = true
		return nil
	}

	var sets []string
	args := []any{uid}
	for i, f := range cpsProfileFields {
		v := strings.TrimSpace(s.Fields[f.Label])
		if IsBlankAnswer(v) {
			continue // an empty cell never erases what the platform has
		}
		old := ""
		if cur[i] != nil {
			old = *cur[i]
		}
		if f.List {
			items := SplitOptions(v)
			if len(items) == 0 || sameText(strings.Join(items, "\x1f"), old) {
				continue
			}
			args = append(args, items)
		} else {
			if sameText(v, old) {
				continue
			}
			args = append(args, v)
		}
		sets = append(sets, fmt.Sprintf("%s = $%d", f.Column, len(args)))
		out.ProfileChanged = append(out.ProfileChanged, f.Label)
	}
	if len(sets) == 0 {
		return nil
	}
	if !exists {
		if _, err := tx.Exec(ctx, `INSERT INTO user_profile (user_id, source) VALUES ($1, $2)`, uid, SourceCPS); err != nil {
			return fmt.Errorf("create profile: %w", err)
		}
	}
	args = append(args, SourceCPS)
	sets = append(sets, fmt.Sprintf("source = $%d", len(args)))
	if _, err := tx.Exec(ctx, `UPDATE user_profile SET `+strings.Join(sets, ", ")+` WHERE user_id = $1`, args...); err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	return nil
}

func (rep CPSReport) String() string {
	var b strings.Builder
	mode := "COMMIT"
	if rep.DryRun {
		mode = "DRY RUN — nothing written"
	}
	fmt.Fprintf(&b, "\n=== ЦПС import (%s) ===\n", mode)
	for _, f := range rep.Files {
		d, _ := time.Parse("2006-01-02", f.ApprovedOn)
		fmt.Fprintf(&b, "  %-4s утверждён %s  листов: %d\n", f.Department, d.Format("02.01.2006"), len(f.Sheets))
	}

	matched := map[string]int{}
	var written, notFound, superseded, events, dups, dateProblems, blocks, profiles, kept, answersKept int
	for _, o := range rep.Outcomes {
		switch {
		case o.UserID == uuid.Nil:
			notFound++
			continue
		case o.Problem != "":
			superseded++
			continue
		}
		written++
		matched[o.MatchedBy]++
		events += o.Events
		dups += o.DuplicateEvents
		dateProblems += len(o.DateProblems)
		if o.BlockWritten {
			blocks++
		}
		if len(o.ProfileChanged) > 0 {
			profiles++
		}
		if o.ProfileKept {
			kept++
		}
		answersKept += o.AnswersKept
	}
	fmt.Fprintf(&b, "\nsheets            : %d\n", len(rep.Outcomes))
	fmt.Fprintf(&b, "imported          : %d  (по 1F ID %d, по логину %d, по ФИО %d)\n",
		written, matched["1F ID"], matched["логин"], matched["ФИО"])
	fmt.Fprintf(&b, "NOT FOUND         : %d\n", notFound)
	fmt.Fprintf(&b, "superseded        : %d  (тот же сотрудник в более позднем файле)\n", superseded)
	fmt.Fprintf(&b, "\nmovement history  : %d entries written, %d already in the history, %d unreadable dates\n",
		events, dups, dateProblems)
	fmt.Fprintf(&b, "approved blocks   : %d people (сильные/слабые стороны, артефакты, развитие)\n", blocks)
	fmt.Fprintf(&b, "profile fields    : updated for %d people; %d profiles and %d answers left as edited in the platform after the file\n",
		profiles, kept, answersKept)

	section := func(title string, pick func(CPSOutcome) bool, line func(CPSOutcome) string) {
		var lines []string
		for _, o := range rep.Outcomes {
			if pick(o) {
				lines = append(lines, line(o))
			}
		}
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n--- %s (%d) ---\n", title, len(lines))
		for _, l := range lines {
			b.WriteString(l)
		}
	}
	section("NOT FOUND, needs a human", func(o CPSOutcome) bool { return o.UserID == uuid.Nil }, func(o CPSOutcome) string {
		s := fmt.Sprintf("  %-4s %-38s %s\n", o.Department, trimTo(o.FullName, 38), o.Problem)
		for _, c := range o.Candidates {
			s += fmt.Sprintf("           candidate %.3f  %s\n", c.Score, c.FullName)
		}
		return s
	})
	section("superseded", func(o CPSOutcome) bool { return o.UserID != uuid.Nil && o.Problem != "" }, func(o CPSOutcome) string {
		return fmt.Sprintf("  %-4s %-38s %s\n", o.Department, trimTo(o.FullName, 38), o.Problem)
	})
	section("matched by name, worth a look", func(o CPSOutcome) bool { return o.Problem == "" && o.MatchedBy == "ФИО" }, func(o CPSOutcome) string {
		return fmt.Sprintf("  %-4s %-38s → %s\n", o.Department, trimTo(o.FullName, 38), o.MatchName)
	})
	section("account without 1F ID, a 1F employee has nearly the same name — two accounts for one person?",
		func(o CPSOutcome) bool { return o.Problem == "" && o.LooksLike != "" }, func(o CPSOutcome) string {
			return fmt.Sprintf("  %-4s %-38s ~ %s (1F)\n", o.Department, trimTo(o.MatchName, 38), o.LooksLike)
		})
	section("unreadable movement dates", func(o CPSOutcome) bool { return o.Problem == "" && len(o.DateProblems) > 0 }, func(o CPSOutcome) string {
		return fmt.Sprintf("  %-4s %-38s %s\n", o.Department, trimTo(o.FullName, 38), strings.Join(o.DateProblems, "; "))
	})
	section("profile fields updated", func(o CPSOutcome) bool { return o.Problem == "" && len(o.ProfileChanged) > 0 }, func(o CPSOutcome) string {
		return fmt.Sprintf("  %-4s %-38s %s\n", o.Department, trimTo(o.FullName, 38), strings.Join(o.ProfileChanged, ", "))
	})
	return b.String()
}
