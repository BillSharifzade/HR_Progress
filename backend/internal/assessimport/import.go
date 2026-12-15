package assessimport

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hrprogress/internal/competency"
	"hrprogress/internal/profileimport"
)

// Options of a run.
type Options struct {
	// DryRun does everything a real run does, inside a transaction that is
	// rolled back.
	DryRun bool
	// Replace deletes the plan's campaigns that already exist (unless one is
	// published) and loads them afresh. Without it an existing title stops
	// the run.
	Replace bool
	// Roster is what 1F currently holds; required to create anyone.
	Roster *profileimport.OneFRoster
}

// ErrNotCommitted is returned by a run that found problems and wrote nothing.
var ErrNotCommitted = errors.New("problems found: nothing was written")

type Importer struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Importer { return &Importer{pool: pool} }

type employee struct {
	ID       uuid.UUID
	FullName string
	Active   bool
}

// Run loads the workbooks as the plan says. The report is returned even when
// the run ends in ErrNotCommitted.
func (im *Importer) Run(ctx context.Context, f *File, plan *Plan, opt Options) (*Report, error) {
	rep := newReport(opt.DryRun, len(f.Sheets))

	tx, err := im.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	actor, err := loadActor(ctx, tx, plan.Actor)
	if err != nil {
		return nil, err
	}
	depts, err := loadDepartments(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, c := range plan.Campaigns {
		for _, d := range c.Departments {
			if _, ok := depts[d]; !ok {
				return nil, fmt.Errorf("plan: campaign %q: no department with code %s", c.Title, d)
			}
		}
	}
	if err := clearExisting(ctx, tx, plan, opt.Replace, rep); err != nil {
		return nil, err
	}
	if err := createPeople(ctx, tx, plan, depts, actor, opt.Roster, rep); err != nil {
		return nil, err
	}

	employees, err := loadEmployees(ctx, tx)
	if err != nil {
		return nil, err
	}
	comps, compName, err := loadCompetencies(ctx, tx)
	if err != nil {
		return nil, err
	}

	skip := map[string]bool{}
	for _, n := range plan.Skip {
		skip[profileimport.NormalizedKey(n)] = true
	}
	kept := *f
	kept.Sheets = nil
	for _, sh := range f.Sheets {
		if skip[profileimport.NormalizedKey(sh.Name)] {
			rep.NoCampaign = append(rep.NoCampaign, sh.Department+" / "+sh.Name+" — skipped by the plan")
			continue
		}
		kept.Sheets = append(kept.Sheets, sh)
	}

	campaigns := build(&kept, plan, lookups{
		person:       resolver(employees, plan.Names),
		competencies: comps,
		actor:        actor,
	}, rep)

	names := map[uuid.UUID]string{}
	for _, e := range employees {
		names[e.ID] = e.FullName
	}
	var created []uuid.UUID
	for _, c := range campaigns {
		if len(c.Assessees) == 0 {
			rep.problem("campaign «%s» would be empty: no sheet belongs to it", c.Def.Title)
			continue
		}
		id, cr, err := writeCampaign(ctx, tx, c, plan.Status, actor, depts)
		if err != nil {
			return nil, fmt.Errorf("campaign %q: %w", c.Def.Title, err)
		}
		res := consolidate(c, compName, names)
		cr.Cells, cr.Final, cr.Divergent, cr.NotFinal = res.Cells, res.Final, res.Divergent, res.NotFinal
		rep.Campaigns = append(rep.Campaigns, cr)
		created = append(created, id)
	}

	if len(rep.Unresolved) > 0 {
		rep.problem("%d sheets with marks belong to people the platform does not have: "+
			"add them to names, create or skip in the plan", len(rep.Unresolved))
	}
	if opt.DryRun {
		return rep, nil
	}
	if len(rep.Problems) > 0 {
		return rep, ErrNotCommitted
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	// The matrix marks are derived data the platform computes itself; run its
	// own rule over what was written and report what it stored.
	repo := competency.NewRepository(im.pool)
	for i, id := range created {
		n, err := repo.RecomputePeriod(ctx, id)
		if err != nil {
			return rep, fmt.Errorf("campaign %q is loaded, but its matrix marks could not be computed "+
				"(they are computed again when the API starts): %w", rep.Campaigns[i].Title, err)
		}
		rep.Campaigns[i].Stored = n
	}
	return rep, nil
}

func loadActor(ctx context.Context, tx pgx.Tx, username string) (uuid.UUID, error) {
	var id uuid.UUID
	var admin bool
	err := tx.QueryRow(ctx, `
		SELECT u.id, EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role = 'HR_ADMIN')
		  FROM users u
		 WHERE lower(u.username) = lower($1) AND u.deleted_at IS NULL AND u.is_active`, username).Scan(&id, &admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("plan: actor %q is not an active user", username)
	}
	if err != nil {
		return uuid.Nil, err
	}
	if !admin {
		return uuid.Nil, fmt.Errorf("plan: actor %q is not an HR admin", username)
	}
	return id, nil
}

func loadDepartments(ctx context.Context, tx pgx.Tx) (map[string]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT code, id FROM departments WHERE deleted_at IS NULL AND code IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]uuid.UUID{}
	for rows.Next() {
		var code string
		var id uuid.UUID
		if err := rows.Scan(&code, &id); err != nil {
			return nil, err
		}
		out[code] = id
	}
	return out, rows.Err()
}

func loadEmployees(ctx context.Context, tx pgx.Tx) ([]employee, error) {
	// Deactivated people are kept in: their marks are history all the same.
	rows, err := tx.Query(ctx, `SELECT id, full_name, is_active FROM users WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []employee
	for rows.Next() {
		var e employee
		if err := rows.Scan(&e.ID, &e.FullName, &e.Active); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func loadCompetencies(ctx context.Context, tx pgx.Tx) (map[string]competencyRef, map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, sort_order FROM competencies WHERE deleted_at IS NULL AND is_active`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byName, names := map[string]competencyRef{}, map[uuid.UUID]string{}
	for rows.Next() {
		var c competencyRef
		if err := rows.Scan(&c.ID, &c.Name, &c.Order); err != nil {
			return nil, nil, err
		}
		key := foldCompetency(c.Name)
		if other, dup := byName[key]; dup {
			return nil, nil, fmt.Errorf("two active competencies are named alike: %q and %q", other.Name, c.Name)
		}
		byName[key] = c
		names[c.ID] = c.Name
	}
	return byName, names, rows.Err()
}

// clearExisting refuses to load a campaign twice. With replace it deletes the
// earlier copy instead — unless that one has been published.
func clearExisting(ctx context.Context, tx pgx.Tx, plan *Plan, replace bool, rep *Report) error {
	titles := []string{}
	for _, c := range plan.Campaigns {
		titles = append(titles, c.Title)
	}
	if plan.HeadsOnly != nil {
		titles = append(titles, plan.HeadsOnly.Title)
	}
	rows, err := tx.Query(ctx, `SELECT id, title, status FROM assessment_periods WHERE title = ANY($1)`, titles)
	if err != nil {
		return err
	}
	type existing struct {
		id            uuid.UUID
		title, status string
	}
	var found []existing
	for rows.Next() {
		var e existing
		if err := rows.Scan(&e.id, &e.title, &e.status); err != nil {
			rows.Close()
			return err
		}
		found = append(found, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range found {
		switch {
		case !replace:
			return fmt.Errorf("campaign %q already exists (%s): rename it in the plan or run with -replace", e.title, e.status)
		case e.status == "published" || e.status == "confirmed":
			return fmt.Errorf("campaign %q is %s: it will not be replaced", e.title, e.status)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM assessment_periods WHERE id = $1`, e.id); err != nil {
			return fmt.Errorf("delete campaign %q: %w", e.title, err)
		}
		rep.Replaced = append(rep.Replaced, fmt.Sprintf("%s (was %s)", e.title, e.status))
	}
	return nil
}

// createPeople makes the accounts the plan asks for. A person the platform
// already has is left alone, so a second run creates nobody twice. A person
// 1F plausibly holds is not created unless the plan says why the sync will
// never bring them in: the sync keys on one_f_user_id and could not merge a
// hand-made account with its own later.
func createPeople(ctx context.Context, tx pgx.Tx, plan *Plan, depts map[string]uuid.UUID,
	actor uuid.UUID, roster *profileimport.OneFRoster, rep *Report) error {

	if len(plan.Create) == 0 {
		return nil
	}
	employees, err := loadEmployees(ctx, tx)
	if err != nil {
		return err
	}
	find := resolver(employees, nil)
	for _, n := range plan.Create {
		if ref, ok := find(n.Name); ok {
			rep.AlreadyThere = append(rep.AlreadyThere, fmt.Sprintf("%s (as %s)", n.Name, ref.FullName))
			continue
		}
		if roster == nil {
			return fmt.Errorf("plan: creating %q needs the 1F list (-onef), to be sure 1F does not have them", n.Name)
		}
		if in1F, found := roster.Contains(n.Name); found && strings.TrimSpace(n.NotInSync) == "" {
			rep.problem("%s is not created: 1F has «%s». If that is someone else, or the sync never loads them, "+
				"say why in not_in_sync", n.Name, in1F)
			continue
		} else if found {
			n.NotInSync = fmt.Sprintf("1F has «%s»; %s", in1F, n.NotInSync)
		}

		var deptID *uuid.UUID
		if n.Department != "" {
			id, ok := depts[n.Department]
			if !ok {
				return fmt.Errorf("plan: create %q: no department with code %s", n.Name, n.Department)
			}
			deptID = &id
		}
		id, err := profileimport.CreateEmployee(ctx, tx, n.Name, deptID)
		if err != nil {
			return err
		}
		for _, role := range n.Roles {
			if _, err := tx.Exec(ctx, `
				INSERT INTO user_roles (user_id, role, granted_by) VALUES ($1, $2::role_kind, $3)
				ON CONFLICT DO NOTHING`, id, role, actor); err != nil {
				return fmt.Errorf("create %q: role %s: %w", n.Name, role, err)
			}
		}
		line := n.Name
		if n.Department != "" {
			line += ", " + n.Department
		} else {
			line += ", no department"
		}
		if len(n.Roles) > 0 {
			line += ", roles " + strings.Join(n.Roles, "+")
		}
		if n.NotInSync != "" {
			line += " — " + n.NotInSync
		}
		rep.Created = append(rep.Created, line)
	}
	return nil
}

// resolver ties a name from a workbook to a user. A name the plan maps must
// then be found letter for letter; any other goes through the same matcher
// the questionnaire import uses, which refuses rather than guess.
func resolver(employees []employee, planNames map[string]string) func(string) (personRef, bool) {
	list := make([]profileimport.Employee, len(employees))
	byID := make(map[uuid.UUID]employee, len(employees))
	byKey := map[string][]employee{}
	for i, e := range employees {
		list[i] = profileimport.Employee{ID: e.ID, FullName: e.FullName}
		byID[e.ID] = e
		k := profileimport.NormalizedKey(e.FullName)
		byKey[k] = append(byKey[k], e)
	}
	mapped := map[string]string{}
	for from, to := range planNames {
		mapped[profileimport.NormalizedKey(from)] = to
	}
	ref := func(e employee, how string, score float64) personRef {
		return personRef{ID: e.ID, FullName: e.FullName, Active: e.Active, How: how, Score: score}
	}

	return func(name string) (personRef, bool) {
		target, planned := mapped[profileimport.NormalizedKey(name)]
		if !planned {
			target = name
		}
		switch same := byKey[profileimport.NormalizedKey(target)]; {
		case len(same) == 1 && planned:
			return ref(same[0], "plan", 1), true
		case len(same) == 1:
			return ref(same[0], "exact", 1), true
		case len(same) > 1:
			return personRef{Candidates: fmt.Sprintf(" — %d users are named «%s»", len(same), target)}, false
		case planned:
			return personRef{Candidates: fmt.Sprintf(" — the plan maps it to «%s», and nobody is named that", target)}, false
		}

		m := profileimport.MatchName(target, list)
		if m.Status != profileimport.MatchUnresolved {
			return ref(byID[m.UserID], strings.ToLower(string(m.Status)), m.Score), true
		}
		var cands []string
		for _, c := range m.Candidates {
			cands = append(cands, fmt.Sprintf("%.2f %s", c.Score, c.FullName))
		}
		if len(cands) == 0 {
			return personRef{}, false
		}
		return personRef{Candidates: " — nearest: " + strings.Join(cands, "; ")}, false
	}
}

// writeCampaign inserts one campaign with everything under it.
func writeCampaign(ctx context.Context, tx pgx.Tx, c *campaignBuild, status string, actor uuid.UUID,
	depts map[string]uuid.UUID) (uuid.UUID, CampaignReport, error) {

	cr := CampaignReport{
		Title:       c.Def.Title,
		Period:      c.Start.Format("02.01.2006") + "–" + c.End.Format("02.01.2006"),
		Status:      status,
		Departments: c.Departments,
		Assessees:   len(c.Assessees),
		Criteria:    len(c.Criteria),
		Marks:       map[string]int{},
		Stored:      -1,
	}

	// A campaign of one department is filed under it; one that spans several
	// has only its targets.
	var deptID *uuid.UUID
	if len(c.Departments) == 1 {
		id := depts[c.Departments[0]]
		deptID = &id
	}
	var periodID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO assessment_periods (title, department_id, period_start, period_end, is_active, status, created_by)
		VALUES ($1, $2, $3, $4, true, $5, $6)
		RETURNING id`,
		c.Def.Title, deptID, c.Start, c.End, status, actor).Scan(&periodID); err != nil {
		return uuid.Nil, cr, fmt.Errorf("insert period: %w", err)
	}
	for _, code := range c.Departments {
		if _, err := tx.Exec(ctx, `
			INSERT INTO assessment_period_departments (period_id, department_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, periodID, depts[code]); err != nil {
			return uuid.Nil, cr, fmt.Errorf("target %s: %w", code, err)
		}
	}
	for i, comp := range c.Criteria {
		if _, err := tx.Exec(ctx, `
			INSERT INTO assessment_criteria (period_id, competency_id, sort_order) VALUES ($1, $2, $3)`,
			periodID, comp, (i+1)*10); err != nil {
			return uuid.Nil, cr, fmt.Errorf("criterion: %w", err)
		}
	}

	sort.Slice(c.Assessors, func(i, j int) bool { return c.Assessors[i].FullName < c.Assessors[j].FullName })
	scored := map[uuid.UUID]int{}
	for _, a := range c.Assessees {
		for _, id := range a.Assessors {
			scored[id]++
		}
	}
	for _, a := range c.Assessors {
		if _, err := tx.Exec(ctx, `
			INSERT INTO assessment_participants (period_id, user_id, role) VALUES ($1, $2, 'ASSESSOR')
			ON CONFLICT DO NOTHING`, periodID, a.ID); err != nil {
			return uuid.Nil, cr, fmt.Errorf("assessor %s: %w", a.FullName, err)
		}
		cr.Assessors = append(cr.Assessors, fmt.Sprintf("%s (%d people)", a.FullName, scored[a.ID]))
	}

	for _, a := range c.Assessees {
		if _, err := tx.Exec(ctx, `
			INSERT INTO assessment_assessees (period_id, user_id, status) VALUES ($1, $2, 'participant')`,
			periodID, a.Ref.ID); err != nil {
			return uuid.Nil, cr, fmt.Errorf("assessee %s: %w", a.Ref.FullName, err)
		}
		// Each person is tied to the assessors who actually scored them, so
		// an assessor who sat out one group does not hold its marks back.
		for _, assessor := range a.Assessors {
			if _, err := tx.Exec(ctx, `
				INSERT INTO assessment_assessee_assessors (period_id, assessee_user_id, assessor_user_id)
				VALUES ($1, $2, $3)`, periodID, a.Ref.ID, assessor); err != nil {
				return uuid.Nil, cr, fmt.Errorf("assign assessor to %s: %w", a.Ref.FullName, err)
			}
		}
		for _, m := range a.Marks {
			if _, err := tx.Exec(ctx, `
				INSERT INTO assessment_scores
				    (period_id, employee_id, competency_id, assessor_role, user_id, score, feedback, assessed_by, assessed_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $5, $8)`,
				periodID, a.Ref.ID, m.Competency, m.Role, m.By, m.Score, m.Feedback, a.At); err != nil {
				return uuid.Nil, cr, fmt.Errorf("mark of %s: %w", a.Ref.FullName, err)
			}
			if m.Score != nil {
				cr.Marks[m.Role]++
			}
			if m.Feedback != nil {
				cr.Feedback++
			}
		}
	}
	return periodID, cr, nil
}
