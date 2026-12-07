package competency

// flow.go — how a mark moves through an assessment campaign:
//
//   who may score whom (ScopeFor) → the mark is saved (assessment_scores)
//   → the cell is consolidated (MaybeFinalize / Consolidate) into
//     assessment_consolidated — the matrix mark
//   → read by «Мои результаты», the worker's profile (WorkerResults), the
//     department matrix (DepartmentMarks), campaign results (PeriodResults),
//     the dashboard and the XLSX export.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	// ErrPeriodLocked: the campaign no longer accepts marks.
	ErrPeriodLocked = errors.New("campaign does not accept marks in its current status")
	// ErrOutOfScope: the evaluator may not mark this person or competency.
	ErrOutOfScope = errors.New("not allowed to score this employee or competency")
)

// periodDeptsSQL lists every department a campaign covers: its primary
// department, the targeted ones (FR-AS1) and those of its assessees. $1 is the
// period id. Until 0019 only the primary department counted, so heads of a
// second targeted department never saw the campaign.
const periodDeptsSQL = `
	SELECT department_id FROM assessment_periods WHERE id = $1 AND department_id IS NOT NULL
	UNION SELECT department_id FROM assessment_period_departments WHERE period_id = $1
	UNION SELECT u.department_id FROM assessment_assessees aa JOIN users u ON u.id = aa.user_id
	       WHERE aa.period_id = $1 AND u.department_id IS NOT NULL`

const periodSectionsSQL = `
	SELECT section_id FROM assessment_period_sections WHERE period_id = $1
	UNION SELECT u.section_id FROM assessment_assessees aa JOIN users u ON u.id = aa.user_id
	       WHERE aa.period_id = $1 AND u.section_id IS NOT NULL`

// MyRolesIn returns the roles the user holds in a campaign — ASSESSOR from
// assessment_participants, and HEAD / DEPT_HEAD / DCR_HEAD derived from the
// org structure. nil when the user has no role in it.
func (r *Repository) MyRolesIn(ctx context.Context, periodID, userID uuid.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT role FROM (
		  SELECT role::text FROM assessment_participants
		   WHERE period_id = $1 AND user_id = $2
		  UNION
		  SELECT 'HEAD' FROM user_roles ur
		    JOIN sections s ON s.id = ur.scope_section_id AND s.deleted_at IS NULL
		   WHERE ur.user_id = $2 AND ur.role = 'SECTION_HEAD'
		     AND (s.department_id IN (`+periodDeptsSQL+`) OR s.id IN (`+periodSectionsSQL+`))
		  UNION
		  SELECT 'DEPT_HEAD' FROM user_roles ur
		   WHERE ur.user_id = $2 AND ur.role = 'DEPT_HEAD'
		     AND ur.scope_department_id IN (`+periodDeptsSQL+`)
		  UNION
		  SELECT 'DCR_HEAD' FROM user_roles ur
		    JOIN departments d ON d.id = ur.scope_department_id
		     AND d.deleted_at IS NULL AND d.code = 'ДЧР'
		   WHERE ur.user_id = $2 AND ur.role = 'DEPT_HEAD'
		     AND EXISTS (SELECT 1 FROM assessment_periods WHERE id = $1)
		) src ORDER BY role`, periodID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []string
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

// ListMyPeriods returns the campaigns this user evaluates in. There are tens
// of campaigns at most, so roles are resolved per campaign with the same
// MyRolesIn the save path checks — the list can never offer a campaign the
// save would then refuse.
func (r *Repository) ListMyPeriods(ctx context.Context, userID uuid.UUID) ([]MyPeriod, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.title, p.period_start, p.period_end, p.is_active, p.status,
		       d.name, p.department_id
		  FROM assessment_periods p
		  LEFT JOIN departments d ON d.id = p.department_id
		 ORDER BY p.period_start DESC`)
	if err != nil {
		return nil, err
	}
	var all []MyPeriod
	for rows.Next() {
		var m MyPeriod
		if err := rows.Scan(&m.PeriodID, &m.Title, &m.PeriodStart, &m.PeriodEnd, &m.IsActive,
			&m.Status, &m.Department, &m.DepartmentID); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]MyPeriod, 0)
	for _, m := range all {
		roles, err := r.MyRolesIn(ctx, m.PeriodID, userID)
		if err != nil {
			return nil, err
		}
		if len(roles) == 0 {
			continue
		}
		m.Roles = roles
		out = append(out, m)
	}
	return out, nil
}

// AcceptsMarks reports whether evaluators may still save marks. A campaign
// from the matrix page («Создать период») stays in draft forever and is how HR
// records an offline assessment, so draft accepts marks; a published one never
// does, and once confirmed only HR may still correct it.
func AcceptsMarks(status string, isAdmin bool) bool {
	switch status {
	case StatusPublished:
		return false
	case StatusConfirmed:
		return isAdmin
	}
	return true
}

// periodHasAssessees reports whether the campaign names its assessees. Those
// created on the matrix page do not; for them the department's active staff
// is the list.
func (r *Repository) periodHasAssessees(ctx context.Context, periodID uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM assessment_assessees WHERE period_id = $1)`, periodID).Scan(&ok)
	return ok, err
}

// periodPeople returns who is assessed in a campaign: its assessees, or for a
// campaign without any, the active staff of its department.
func (r *Repository) periodPeople(ctx context.Context, p Period) ([]WorkEmployee, error) {
	has, err := r.periodHasAssessees(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var q string
	var arg any
	if has {
		q = `SELECT u.id, u.full_name, u.grade_id, g.name, g.level, u.department_id, d.name, u.section_id
		       FROM assessment_assessees aa
		       JOIN users u ON u.id = aa.user_id
		       LEFT JOIN grades g ON g.id = u.grade_id
		       LEFT JOIN departments d ON d.id = u.department_id
		      WHERE aa.period_id = $1
		      ORDER BY d.name NULLS LAST, g.level NULLS LAST, u.full_name`
		arg = p.ID
	} else {
		if p.DepartmentID == nil {
			return []WorkEmployee{}, nil
		}
		q = `SELECT u.id, u.full_name, u.grade_id, g.name, g.level, u.department_id, d.name, u.section_id
		       FROM users u
		       LEFT JOIN grades g ON g.id = u.grade_id
		       LEFT JOIN departments d ON d.id = u.department_id
		      WHERE u.department_id = $1 AND u.is_active AND u.deleted_at IS NULL
		      ORDER BY g.level NULLS LAST, u.full_name`
		arg = *p.DepartmentID
	}
	rows, err := r.db.Query(ctx, q, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WorkEmployee, 0)
	for rows.Next() {
		var e WorkEmployee
		if err := rows.Scan(&e.ID, &e.FullName, &e.GradeID, &e.GradeName, &e.GradeLevel,
			&e.DepartmentID, &e.DepartmentName, &e.SectionID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PeriodCompetencies returns what a campaign assesses: its criteria, or for a
// campaign without criteria, the competencies its department's matrix
// requires.
func (r *Repository) PeriodCompetencies(ctx context.Context, p Period) ([]PeriodCompetency, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.id, COALESCE(ac.name, c.name), c.kind::text, c.code, ac.min_score
		  FROM assessment_criteria ac
		  JOIN competencies c ON c.id = ac.competency_id
		 WHERE ac.period_id = $1
		 ORDER BY ac.sort_order, c.sort_order, c.name`, p.ID)
	if err != nil {
		return nil, err
	}
	out, err := scanPeriodCompetencies(rows)
	if err != nil || len(out) > 0 || p.DepartmentID == nil {
		return out, err
	}
	rows, err = r.db.Query(ctx, `
		SELECT DISTINCT ON (c.sort_order, c.id) c.id, c.name, c.kind::text, c.code, NULL::int
		  FROM dept_competency_requirements dcr
		  JOIN competencies c ON c.id = dcr.competency_id AND c.deleted_at IS NULL
		 WHERE dcr.department_id = $1
		 ORDER BY c.sort_order, c.id`, *p.DepartmentID)
	if err != nil {
		return nil, err
	}
	return scanPeriodCompetencies(rows)
}

func scanPeriodCompetencies(rows pgx.Rows) ([]PeriodCompetency, error) {
	defer rows.Close()
	out := make([]PeriodCompetency, 0)
	for rows.Next() {
		var c PeriodCompetency
		if err := rows.Scan(&c.CompetencyID, &c.Name, &c.Kind, &c.Code, &c.MinScore); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// assignmentsIn returns the explicit per-assessee assessor sets (FR-AS4) and
// the campaign's assessor group.
func (r *Repository) assignmentsIn(ctx context.Context, periodID uuid.UUID) (map[uuid.UUID][]uuid.UUID, []uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `
		SELECT assessee_user_id, assessor_user_id
		  FROM assessment_assessee_assessors WHERE period_id = $1`, periodID)
	if err != nil {
		return nil, nil, err
	}
	explicit := map[uuid.UUID][]uuid.UUID{}
	for rows.Next() {
		var assessee, assessor uuid.UUID
		if err := rows.Scan(&assessee, &assessor); err != nil {
			rows.Close()
			return nil, nil, err
		}
		explicit[assessee] = append(explicit[assessee], assessor)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	group, err := r.AssessorParticipants(ctx, periodID)
	return explicit, group, err
}

func requiredFor(employee uuid.UUID, explicit map[uuid.UUID][]uuid.UUID, group []uuid.UUID) []uuid.UUID {
	if ids := explicit[employee]; len(ids) > 0 {
		return ids
	}
	return group
}

// ScopeFor works out, for each of the user's roles in a campaign, whom they
// evaluate:
//
//	ASSESSOR  — the assessees assigned to them; an assessee with nobody
//	            assigned individually is evaluated by the whole assessor group
//	HEAD      — assessees in the sections they head
//	DEPT_HEAD — assessees in the departments they head
//	DCR_HEAD  — every assessee
//
// Nobody evaluates themselves.
func (r *Repository) ScopeFor(ctx context.Context, p Period, userID uuid.UUID, roles []string) (map[string][]WorkEmployee, error) {
	people, err := r.periodPeople(ctx, p)
	if err != nil {
		return nil, err
	}
	explicit, group, err := r.assignmentsIn(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	inGroup := false
	for _, id := range group {
		inGroup = inGroup || id == userID
	}

	mySections, myDepts := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	rows, err := r.db.Query(ctx, `
		SELECT role::text, scope_section_id, scope_department_id
		  FROM user_roles WHERE user_id = $1 AND role IN ('SECTION_HEAD', 'DEPT_HEAD')`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var role string
		var sec, dept *uuid.UUID
		if err := rows.Scan(&role, &sec, &dept); err != nil {
			rows.Close()
			return nil, err
		}
		if role == "SECTION_HEAD" && sec != nil {
			mySections[*sec] = true
		}
		if role == "DEPT_HEAD" && dept != nil {
			myDepts[*dept] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := map[string][]WorkEmployee{}
	for _, role := range roles {
		list := make([]WorkEmployee, 0)
		for _, e := range people {
			if e.ID == userID {
				continue
			}
			ok := false
			switch role {
			case "ASSESSOR":
				if ids := explicit[e.ID]; len(ids) > 0 {
					for _, id := range ids {
						ok = ok || id == userID
					}
				} else {
					ok = inGroup
				}
			case "HEAD":
				ok = e.SectionID != nil && mySections[*e.SectionID]
			case "DEPT_HEAD":
				ok = e.DepartmentID != nil && myDepts[*e.DepartmentID]
			case "DCR_HEAD":
				ok = true
			}
			if ok {
				list = append(list, e)
			}
		}
		out[role] = list
	}
	return out, nil
}

// CheckCanScore validates one mark before it is written. HR may also enter
// marks on behalf of the four evaluator columns (HEAD, DEPT_HEAD, HRA —
// «Ассессор», DCR_HEAD), which is how an assessment held on paper is recorded;
// such a mark is stored under the HR user's id in that role.
func (s *Service) CheckCanScore(ctx context.Context, p Period, userID uuid.UUID, isAdmin bool, req UpsertScoreRequest, role string, roles []string, scope map[string][]WorkEmployee, comps map[uuid.UUID]bool) error {
	if !AcceptsMarks(p.Status, isAdmin) {
		return ErrPeriodLocked
	}
	if req.EmployeeID == userID {
		return fmt.Errorf("%w: self-assessment", ErrOutOfScope)
	}
	if len(comps) > 0 && !comps[req.CompetencyID] {
		return fmt.Errorf("%w: competency is not a criterion of this campaign", ErrOutOfScope)
	}
	holds := false
	for _, r := range roles {
		holds = holds || r == role
	}
	if !holds {
		if isAdmin && (role == "HEAD" || role == "DEPT_HEAD" || role == "DCR_HEAD" || role == "HRA") {
			people, err := s.repo.periodPeople(ctx, p)
			if err != nil {
				return err
			}
			for _, e := range people {
				if e.ID == req.EmployeeID {
					return nil
				}
			}
			return fmt.Errorf("%w: not an assessee of this campaign", ErrOutOfScope)
		}
		return ErrRoleNotInParticipant
	}
	for _, e := range scope[role] {
		if e.ID == req.EmployeeID {
			return nil
		}
	}
	return fmt.Errorf("%w: employee is not assigned to you in this role", ErrOutOfScope)
}

// ── Consolidation ───────────────────────────────────────────────────────────

func (r *Repository) cellRows(ctx context.Context, periodID, employeeID, competencyID uuid.UUID) ([]MarkRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT assessor_role, user_id, score FROM assessment_scores
		 WHERE period_id = $1 AND employee_id = $2 AND competency_id = $3
		   AND score IS NOT NULL`, periodID, employeeID, competencyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MarkRow
	for rows.Next() {
		var m MarkRow
		if err := rows.Scan(&m.Role, &m.UserID, &m.Score); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MaybeFinalize recomputes one cell and writes its matrix mark to
// assessment_consolidated, or removes the row when the cell is not (or no
// longer) final. Idempotent; called after every save and by RecomputePeriod.
func (r *Repository) MaybeFinalize(ctx context.Context, periodID, employeeID, competencyID uuid.UUID) error {
	p, err := r.GetPeriod(ctx, periodID)
	if err != nil {
		return err
	}
	return r.finalizeCell(ctx, p, employeeID, competencyID, nil, nil)
}

// finalizeCell does the work of MaybeFinalize. people / comps, when given,
// are the campaign's assessees and criteria already loaded by the caller.
func (r *Repository) finalizeCell(ctx context.Context, p Period, employeeID, competencyID uuid.UUID,
	people map[uuid.UUID]bool, comps map[uuid.UUID]bool) error {

	if people == nil || comps == nil {
		var err error
		if people, comps, err = r.periodSets(ctx, p); err != nil {
			return err
		}
	}
	drop := func() error {
		_, err := r.db.Exec(ctx, `
			DELETE FROM assessment_consolidated
			 WHERE period_id = $1 AND employee_id = $2 AND competency_id = $3`,
			p.ID, employeeID, competencyID)
		return err
	}
	// A mark for someone removed from the campaign, or for a competency that
	// is not one of its criteria, is kept as raw history but never counts.
	if (len(people) > 0 && !people[employeeID]) || (len(comps) > 0 && !comps[competencyID]) {
		return drop()
	}

	rows, err := r.cellRows(ctx, p.ID, employeeID, competencyID)
	if err != nil {
		return err
	}
	explicit, group, err := r.assignmentsIn(ctx, p.ID)
	if err != nil {
		return err
	}
	res := Consolidate(CellInput{Rows: rows, RequiredAssessors: requiredFor(employeeID, explicit, group)})
	if !res.Final {
		return drop()
	}
	voices, err := json.Marshal(res.Voices)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO assessment_consolidated (period_id, employee_id, competency_id, avg_score, voices, divergent)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (period_id, employee_id, competency_id)
		  DO UPDATE SET avg_score = EXCLUDED.avg_score, voices = EXCLUDED.voices,
		                divergent = EXCLUDED.divergent, finalized_at = now()
		  WHERE assessment_consolidated.avg_score IS DISTINCT FROM EXCLUDED.avg_score
		     OR assessment_consolidated.voices    IS DISTINCT FROM EXCLUDED.voices
		     OR assessment_consolidated.divergent IS DISTINCT FROM EXCLUDED.divergent`,
		p.ID, employeeID, competencyID, res.Mark, voices, res.Divergent)
	return err
}

// periodSets returns the campaign's assessees (empty when it names none) and
// its criteria (empty when it has none) as lookup sets.
func (r *Repository) periodSets(ctx context.Context, p Period) (people, comps map[uuid.UUID]bool, err error) {
	people, comps = map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	rows, err := r.db.Query(ctx, `SELECT user_id FROM assessment_assessees WHERE period_id = $1`, p.ID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, err
		}
		people[id] = true
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT competency_id FROM assessment_criteria WHERE period_id = $1`, p.ID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, err
		}
		comps[id] = true
	}
	rows.Close()
	return people, comps, rows.Err()
}

// RecomputePeriod re-derives every matrix mark of a campaign from its raw
// marks. Needed whenever something other than a mark changes the outcome —
// assessors reassigned, an assessee removed, criteria edited — and before the
// campaign moves to review, confirmation or publication.
func (r *Repository) RecomputePeriod(ctx context.Context, periodID uuid.UUID) (int, error) {
	p, err := r.GetPeriod(ctx, periodID)
	if err != nil {
		return 0, err
	}
	people, comps, err := r.periodSets(ctx, p)
	if err != nil {
		return 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT employee_id, competency_id FROM assessment_scores WHERE period_id = $1
		UNION
		SELECT employee_id, competency_id FROM assessment_consolidated WHERE period_id = $1`, periodID)
	if err != nil {
		return 0, err
	}
	type cell struct{ e, c uuid.UUID }
	var cells []cell
	for rows.Next() {
		var c cell
		if err := rows.Scan(&c.e, &c.c); err != nil {
			rows.Close()
			return 0, err
		}
		cells = append(cells, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, c := range cells {
		if err := r.finalizeCell(ctx, p, c.e, c.c, people, comps); err != nil {
			return 0, err
		}
	}
	var n int
	err = r.db.QueryRow(ctx, `SELECT count(*) FROM assessment_consolidated WHERE period_id = $1`, periodID).Scan(&n)
	return n, err
}

// RecomputeAll recomputes every campaign. Run once at start-up: consolidated
// marks are derived data, and campaigns saved under the old rule (which waited
// for every assessor of the whole campaign) get their missing marks.
func (r *Repository) RecomputeAll(ctx context.Context) (periods, marks int, err error) {
	rows, err := r.db.Query(ctx, `SELECT id FROM assessment_periods`)
	if err != nil {
		return 0, 0, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		n, err := r.RecomputePeriod(ctx, id)
		if err != nil {
			return periods, marks, fmt.Errorf("period %s: %w", id, err)
		}
		periods++
		marks += n
	}
	return periods, marks, nil
}

// ── Readers ─────────────────────────────────────────────────────────────────

// PeriodResults builds the campaign results table HR reviews before
// confirming: every assessee × criterion with its voices, how many of the
// required assessors have scored, and the matrix mark when final.
func (r *Repository) PeriodResults(ctx context.Context, periodID uuid.UUID) (PeriodResultsView, error) {
	p, err := r.GetPeriod(ctx, periodID)
	if err != nil {
		return PeriodResultsView{}, ErrNotFound
	}
	people, err := r.periodPeople(ctx, p)
	if err != nil {
		return PeriodResultsView{}, err
	}
	comps, err := r.PeriodCompetencies(ctx, p)
	if err != nil {
		return PeriodResultsView{}, err
	}
	explicit, group, err := r.assignmentsIn(ctx, periodID)
	if err != nil {
		return PeriodResultsView{}, err
	}
	type key struct{ e, c uuid.UUID }
	marks := map[key][]MarkRow{}
	rows, err := r.db.Query(ctx, `
		SELECT employee_id, competency_id, assessor_role, user_id, score
		  FROM assessment_scores WHERE period_id = $1 AND score IS NOT NULL`, periodID)
	if err != nil {
		return PeriodResultsView{}, err
	}
	for rows.Next() {
		var k key
		var m MarkRow
		if err := rows.Scan(&k.e, &k.c, &m.Role, &m.UserID, &m.Score); err != nil {
			rows.Close()
			return PeriodResultsView{}, err
		}
		marks[k] = append(marks[k], m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PeriodResultsView{}, err
	}
	reqs, err := r.requirementLookup(ctx, people)
	if err != nil {
		return PeriodResultsView{}, err
	}

	view := PeriodResultsView{Period: p, Competencies: comps, Rows: make([]PeriodResultRow, 0, len(people))}
	for _, e := range people {
		row := PeriodResultRow{Employee: e, Cells: make([]PeriodResultCell, 0, len(comps))}
		for _, c := range comps {
			res := Consolidate(CellInput{Rows: marks[key{e.ID, c.CompetencyID}], RequiredAssessors: requiredFor(e.ID, explicit, group)})
			cell := PeriodResultCell{
				CompetencyID: c.CompetencyID, Final: res.Final, Voices: res.Voices,
				AssessorsScored: res.AssessorsScored, AssessorsRequired: res.AssessorsRequired,
				Divergent: res.Divergent,
			}
			if res.HasVoices {
				m := res.Mark
				cell.Mark = &m
			}
			if e.DepartmentID != nil && e.GradeLevel != nil {
				if rq, ok := reqs[reqKey{*e.DepartmentID, *e.GradeLevel, c.CompetencyID}]; ok {
					cell.RequiredMin = rq.min
					cell.IsKey = rq.key
				}
			}
			view.CellsTotal++
			if res.Final {
				view.CellsFinal++
			}
			row.Cells = append(row.Cells, cell)
		}
		view.Rows = append(view.Rows, row)
	}
	return view, nil
}

type reqKey struct {
	dept  uuid.UUID
	level int
	comp  uuid.UUID
}

type reqVal struct {
	min *int
	key bool
}

// requirementLookup loads the matrix requirements of every department the
// given people belong to.
func (r *Repository) requirementLookup(ctx context.Context, people []WorkEmployee) (map[reqKey]reqVal, error) {
	depts := map[uuid.UUID]bool{}
	for _, e := range people {
		if e.DepartmentID != nil {
			depts[*e.DepartmentID] = true
		}
	}
	ids := make([]uuid.UUID, 0, len(depts))
	for id := range depts {
		ids = append(ids, id)
	}
	out := map[reqKey]reqVal{}
	rows, err := r.db.Query(ctx, `
		SELECT dcr.department_id, g.level, dcr.competency_id, dcr.required_min, dcr.is_key
		  FROM dept_competency_requirements dcr
		  JOIN grades g ON g.id = dcr.grade_id
		 WHERE dcr.department_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k reqKey
		var v reqVal
		if err := rows.Scan(&k.dept, &k.level, &k.comp, &v.min, &v.key); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// RequirementsFor returns the requirement rows of the departments of the
// given people, for the scoring screen's «Мин.» column.
func (r *Repository) RequirementsFor(ctx context.Context, people []WorkEmployee) ([]RequirementLite, error) {
	lookup, err := r.requirementLookup(ctx, people)
	if err != nil {
		return nil, err
	}
	out := make([]RequirementLite, 0, len(lookup))
	for k, v := range lookup {
		out = append(out, RequirementLite{DepartmentID: k.dept, GradeLevel: k.level, CompetencyID: k.comp, RequiredMin: v.min, IsKey: v.key})
	}
	return out, nil
}

// WorkerResults returns a worker's matrix marks campaign by campaign, set
// against the requirement of their current department and grade. Only
// published campaigns unless includeUnpublished.
func (r *Repository) WorkerResults(ctx context.Context, workerID uuid.UUID, includeUnpublished bool) ([]WorkerResult, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ac.period_id, p.title, p.status, p.period_start, p.period_end, p.published_at,
		       ac.competency_id, c.name, c.kind::text, ac.avg_score::float8, ac.voices, ac.divergent,
		       dcr.required_min, COALESCE(dcr.is_key, false)
		  FROM assessment_consolidated ac
		  JOIN assessment_periods p ON p.id = ac.period_id
		  JOIN competencies c ON c.id = ac.competency_id
		  JOIN users u ON u.id = ac.employee_id
		  LEFT JOIN dept_competency_requirements dcr
		         ON dcr.department_id = u.department_id AND dcr.grade_id = u.grade_id
		        AND dcr.competency_id = ac.competency_id
		 WHERE ac.employee_id = $1 AND ($2 OR p.status = 'published')
		 ORDER BY p.period_end DESC, p.id, c.sort_order, c.name`, workerID, includeUnpublished)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WorkerResult, 0)
	for rows.Next() {
		var w WorkerResult
		var voices []byte
		if err := rows.Scan(&w.PeriodID, &w.PeriodTitle, &w.Status, &w.PeriodStart, &w.PeriodEnd, &w.PublishedAt,
			&w.CompetencyID, &w.CompetencyName, &w.Kind, &w.Mark, &voices, &w.Divergent,
			&w.RequiredMin, &w.IsKey); err != nil {
			return nil, err
		}
		w.Voices = map[string]float64{}
		_ = json.Unmarshal(voices, &w.Voices)
		if w.RequiredMin != nil {
			gap := w.Mark - float64(*w.RequiredMin)
			w.Gap = &gap
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// DepartmentMarks is the competency matrix of a department's people: for each
// active employee the latest matrix mark per competency. Only published
// campaigns unless includeUnpublished; sections, when non-nil, limits it to
// the given sections (a section head's view).
func (r *Repository) DepartmentMarks(ctx context.Context, deptID uuid.UUID, includeUnpublished bool, sections []uuid.UUID) ([]DeptMarksRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.full_name, g.level, g.name, s.name
		  FROM users u
		  LEFT JOIN grades g ON g.id = u.grade_id
		  LEFT JOIN sections s ON s.id = u.section_id
		 WHERE u.department_id = $1 AND u.is_active AND u.deleted_at IS NULL
		   AND ($2::uuid[] IS NULL OR u.section_id = ANY($2::uuid[]))
		 ORDER BY g.level NULLS LAST, u.full_name`, deptID, sections)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]int{}
	out := make([]DeptMarksRow, 0)
	for rows.Next() {
		var d DeptMarksRow
		if err := rows.Scan(&d.EmployeeID, &d.FullName, &d.GradeLevel, &d.GradeName, &d.SectionName); err != nil {
			rows.Close()
			return nil, err
		}
		d.Marks = map[string]DeptMark{}
		byID[d.EmployeeID] = len(out)
		out = append(out, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = r.db.Query(ctx, `
		SELECT DISTINCT ON (ac.employee_id, ac.competency_id)
		       ac.employee_id, ac.competency_id, ac.avg_score::float8, ac.divergent,
		       p.id, p.title, p.status, p.period_end
		  FROM assessment_consolidated ac
		  JOIN assessment_periods p ON p.id = ac.period_id
		  JOIN users u ON u.id = ac.employee_id
		 WHERE u.department_id = $1 AND ($2 OR p.status = 'published')
		 ORDER BY ac.employee_id, ac.competency_id, p.period_end DESC, ac.finalized_at DESC`,
		deptID, includeUnpublished)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var emp, comp uuid.UUID
		var m DeptMark
		if err := rows.Scan(&emp, &comp, &m.Mark, &m.Divergent, &m.PeriodID, &m.PeriodTitle, &m.Status, &m.PeriodEnd); err != nil {
			return nil, err
		}
		if i, ok := byID[emp]; ok {
			out[i].Marks[comp.String()] = m
		}
	}
	return out, rows.Err()
}

// ── Viewer scope ────────────────────────────────────────────────────────────

// ViewerScope is what a user leads in the org structure.
type ViewerScope struct {
	Sections map[uuid.UUID]bool
	Depts    map[uuid.UUID]bool
	IsDCR    bool // head of ДЧР: sees results across the organisation
}

func (r *Repository) ViewerScopeOf(ctx context.Context, userID uuid.UUID) (ViewerScope, error) {
	v := ViewerScope{Sections: map[uuid.UUID]bool{}, Depts: map[uuid.UUID]bool{}}
	rows, err := r.db.Query(ctx, `
		SELECT ur.role::text, ur.scope_section_id, ur.scope_department_id, COALESCE(d.code, '')
		  FROM user_roles ur
		  LEFT JOIN departments d ON d.id = ur.scope_department_id
		 WHERE ur.user_id = $1 AND ur.role IN ('SECTION_HEAD', 'DEPT_HEAD')`, userID)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var role, code string
		var sec, dept *uuid.UUID
		if err := rows.Scan(&role, &sec, &dept, &code); err != nil {
			return v, err
		}
		if role == "SECTION_HEAD" && sec != nil {
			v.Sections[*sec] = true
		}
		if role == "DEPT_HEAD" && dept != nil {
			v.Depts[*dept] = true
			v.IsDCR = v.IsDCR || code == "ДЧР"
		}
	}
	return v, rows.Err()
}

// WorkerPlacement returns a worker's department and section.
func (r *Repository) WorkerPlacement(ctx context.Context, workerID uuid.UUID) (dept, section *uuid.UUID, err error) {
	err = r.db.QueryRow(ctx,
		`SELECT department_id, section_id FROM users WHERE id = $1 AND deleted_at IS NULL`, workerID,
	).Scan(&dept, &section)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	return dept, section, err
}

// ── To-do ───────────────────────────────────────────────────────────────────

// MyTodo counts what the user still has to score: for every campaign that is
// collecting marks, the (employee × competency) cells in their scope they have
// not marked yet, per role. Feeds the «Оценка сотрудников» badge and the
// reminder shown on sign-in — the assessor notification.
func (s *Service) MyTodo(ctx context.Context, userID uuid.UUID) (Todo, error) {
	periods, err := s.repo.ListMyPeriods(ctx, userID)
	if err != nil {
		return Todo{}, err
	}
	todo := Todo{Periods: make([]TodoPeriod, 0)}
	for _, mp := range periods {
		if !collectingMarks(mp.Status, mp.IsActive) {
			continue
		}
		p, err := s.repo.GetPeriod(ctx, mp.PeriodID)
		if err != nil {
			return Todo{}, err
		}
		scope, err := s.repo.ScopeFor(ctx, p, userID, mp.Roles)
		if err != nil {
			return Todo{}, err
		}
		comps, err := s.repo.PeriodCompetencies(ctx, p)
		if err != nil {
			return Todo{}, err
		}
		mine, err := s.repo.MyScoresIn(ctx, p.ID, userID)
		if err != nil {
			return Todo{}, err
		}
		done := map[string]bool{}
		for _, sc := range mine {
			if sc.Score != nil {
				done[sc.AssessorRole+":"+sc.EmployeeID.String()+":"+sc.CompetencyID.String()] = true
			}
		}
		tp := TodoPeriod{PeriodID: p.ID, Title: p.Title, Status: p.Status, PeriodEnd: p.PeriodEnd}
		pendingPeople := map[uuid.UUID]bool{}
		for role, people := range scope {
			for _, e := range people {
				for _, c := range comps {
					tp.TotalCells++
					if !done[role+":"+e.ID.String()+":"+c.CompetencyID.String()] {
						tp.PendingCells++
						pendingPeople[e.ID] = true
					}
				}
			}
		}
		tp.PendingEmployees = len(pendingPeople)
		if tp.TotalCells == 0 {
			continue
		}
		todo.Periods = append(todo.Periods, tp)
		todo.PendingCells += tp.PendingCells
		if tp.PendingCells > 0 {
			todo.PendingPeriods++
		}
	}
	sort.Slice(todo.Periods, func(i, j int) bool { return todo.Periods[i].PeriodEnd.Before(todo.Periods[j].PeriodEnd) })
	return todo, nil
}

// collectingMarks: a campaign is waiting for marks while assigned or in
// progress; a matrix-page period (always draft) while it is marked active.
func collectingMarks(status string, isActive bool) bool {
	switch status {
	case StatusAssigned, StatusInProgress:
		return true
	case StatusDraft:
		return isActive
	}
	return false
}

// Worklist is everything the scoring screen needs for one campaign.
func (s *Service) Worklist(ctx context.Context, periodID, userID uuid.UUID, isAdmin bool) (WorklistView, error) {
	p, err := s.repo.GetPeriod(ctx, periodID)
	if err != nil {
		return WorklistView{}, ErrNotFound
	}
	roles, err := s.repo.MyRolesIn(ctx, periodID, userID)
	if err != nil {
		return WorklistView{}, err
	}
	if len(roles) == 0 {
		return WorklistView{}, ErrNotParticipant
	}
	scope, err := s.repo.ScopeFor(ctx, p, userID, roles)
	if err != nil {
		return WorklistView{}, err
	}
	comps, err := s.repo.PeriodCompetencies(ctx, p)
	if err != nil {
		return WorklistView{}, err
	}
	var everyone []WorkEmployee
	seen := map[uuid.UUID]bool{}
	for _, list := range scope {
		for _, e := range list {
			if !seen[e.ID] {
				seen[e.ID] = true
				everyone = append(everyone, e)
			}
		}
	}
	reqs, err := s.repo.RequirementsFor(ctx, everyone)
	if err != nil {
		return WorklistView{}, err
	}
	return WorklistView{
		Period: p, Roles: roles, ByRole: scope, Competencies: comps, Requirements: reqs,
		AcceptsMarks: AcceptsMarks(p.Status, isAdmin),
	}, nil
}

// SectionsInDept returns those of the given sections that belong to the
// department.
func (r *Repository) SectionsInDept(ctx context.Context, deptID uuid.UUID, sections map[uuid.UUID]bool) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(sections))
	for id := range sections {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT id FROM sections WHERE department_id = $1 AND id = ANY($2::uuid[]) AND deleted_at IS NULL`,
		deptID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
