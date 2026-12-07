package dashboard

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// activeCampaignStatuses are the statuses that count as "in flight" — a
// campaign someone is still working on. Draft is excluded (not started yet)
// and so is published (finished).
const activeCampaignStatuses = `('assigned', 'in_progress', 'admin_review', 'confirmed')`

// currentMarks is the base of every competency indicator: for each active
// employee and active competency, the matrix mark of the latest PUBLISHED
// campaign (the same mark the competency matrix, the profile and «Мои
// результаты» show), set against the requirement of the employee's current
// department and grade.
//
// Why only published: until publication a mark can still change — HR may
// correct it in review, an assessor may still be missing — and the
// dashboard must not show figures the employees themselves cannot see yet.
// Why only the latest: a person assessed twice must count once, with the
// mark that is in force now.
const currentMarks = `
	cur AS (
	  SELECT DISTINCT ON (ac.employee_id, ac.competency_id)
	         ac.employee_id, ac.competency_id, ac.avg_score::numeric AS mark,
	         dcr.required_min::numeric AS required_min
	    FROM assessment_consolidated ac
	    JOIN assessment_periods p ON p.id = ac.period_id AND p.status = 'published'
	    JOIN users u ON u.id = ac.employee_id AND u.is_active AND u.deleted_at IS NULL
	    JOIN competencies c ON c.id = ac.competency_id AND c.deleted_at IS NULL AND c.is_active
	    LEFT JOIN dept_competency_requirements dcr
	           ON dcr.department_id = u.department_id AND dcr.grade_id = u.grade_id
	          AND dcr.competency_id = ac.competency_id
	   ORDER BY ac.employee_id, ac.competency_id, p.period_end DESC, ac.finalized_at DESC
	)`

func (r *Repository) KPIs(ctx context.Context) (KPIs, error) {
	var k KPIs
	err := r.db.QueryRow(ctx, `
		WITH `+currentMarks+`
		SELECT
		  (SELECT count(*) FROM users
		    WHERE deleted_at IS NULL AND is_active),
		  (SELECT count(*) FROM departments
		    WHERE deleted_at IS NULL AND is_active),
		  (SELECT count(*) FROM competencies
		    WHERE deleted_at IS NULL AND is_active),
		  (SELECT count(*) FROM assessment_periods
		    WHERE status IN `+activeCampaignStatuses+`),
		  (SELECT count(DISTINCT employee_id) FROM cur),
		  (SELECT AVG(mark)::float8 FROM cur),
		  (SELECT count(*) FROM cur WHERE required_min IS NOT NULL),
		  (SELECT count(*) FROM cur WHERE mark < required_min),
		  (SELECT count(DISTINCT employee_id) FROM cur WHERE mark < required_min)`,
	).Scan(&k.ActiveWorkers, &k.Departments, &k.Competencies,
		&k.ActiveCampaigns, &k.AssessedWorkers, &k.AvgScore,
		&k.MarksWithRequirement, &k.MarksBelowRequirement, &k.WorkersBelowRequirement)
	return k, err
}

func (r *Repository) HeadcountByDepartment(ctx context.Context) ([]Bucket, error) {
	return r.buckets(ctx, `
		SELECT d.name, count(u.id)
		  FROM departments d
		  JOIN users u ON u.department_id = d.id
		   AND u.deleted_at IS NULL AND u.is_active
		 WHERE d.deleted_at IS NULL AND d.is_active
		 GROUP BY d.name
		 HAVING count(u.id) > 0
		 ORDER BY count(u.id) DESC`)
}

func (r *Repository) HeadcountByGrade(ctx context.Context) ([]Bucket, error) {
	// Ordered by the grade ladder, not by size — the axis carries that order.
	return r.buckets(ctx, `
		SELECT g.name, count(u.id)
		  FROM grades g
		  LEFT JOIN users u ON u.grade_id = g.id
		   AND u.deleted_at IS NULL AND u.is_active
		 WHERE g.deleted_at IS NULL AND g.is_active
		 GROUP BY g.name, g.level
		 ORDER BY g.level`)
}

// ScoreDistribution buckets the current marks into five 2-point bands across
// the 0–10 scale. Bands are emitted even when empty so the histogram keeps a
// stable x-axis.
func (r *Repository) ScoreDistribution(ctx context.Context) ([]Bucket, error) {
	return r.buckets(ctx, `
		WITH `+currentMarks+`,
		bands(lo, hi, label) AS (
		  VALUES (0, 2, '0–2'), (2, 4, '2–4'), (4, 6, '4–6'),
		         (6, 8, '6–8'), (8, 10, '8–10')
		)
		SELECT b.label,
		       (SELECT count(*) FROM cur
		         WHERE cur.mark >= b.lo
		           AND (cur.mark < b.hi OR (b.hi = 10 AND cur.mark = 10)))
		  FROM bands b
		 ORDER BY b.lo`)
}

func (r *Repository) buckets(ctx context.Context, sql string) ([]Bucket, error) {
	rows, err := r.db.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Bucket, 0)
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.Label, &b.Value); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CompetencyGaps: for each competency, how far the current marks are from
// what each assessed person's own department and grade require. The gap is
// taken person by person and then averaged — comparing an organisation-wide
// mean mark with an organisation-wide mean requirement would set a junior's
// mark against a head's requirement. Marks without a requirement for that
// person (the matrix does not ask for the competency at their grade) are left
// out.
func (r *Repository) CompetencyGaps(ctx context.Context) ([]CompetencyGap, error) {
	rows, err := r.db.Query(ctx, `
		WITH `+currentMarks+`
		SELECT c.id, c.name, c.kind::text,
		       AVG(cur.mark)::float8, AVG(cur.required_min)::float8,
		       AVG(cur.mark - cur.required_min)::float8,
		       count(*), count(*) FILTER (WHERE cur.mark < cur.required_min)
		  FROM cur
		  JOIN competencies c ON c.id = cur.competency_id
		 WHERE cur.required_min IS NOT NULL
		 GROUP BY c.id, c.name, c.kind
		 ORDER BY AVG(cur.mark - cur.required_min), c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CompetencyGap, 0)
	for rows.Next() {
		var g CompetencyGap
		if err := rows.Scan(&g.CompetencyID, &g.Name, &g.Kind,
			&g.AvgScore, &g.RequiredMin, &g.Delta, &g.Assessed, &g.Below); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CampaignProgress: for each running campaign, how many (person ×
// competency) cells already have a final matrix mark, out of those expected.
// People and competencies follow the same rules as the scoring screen: the
// campaign's assessees, or the department's active staff when it names none;
// its criteria, or the department's matrix when it has none.
func (r *Repository) CampaignProgress(ctx context.Context) ([]CampaignStat, error) {
	rows, err := r.db.Query(ctx, `
		WITH p AS (
		  SELECT id, title, status, period_start, department_id
		    FROM assessment_periods
		   WHERE status IN `+activeCampaignStatuses+`
		   ORDER BY period_start DESC
		   LIMIT 8
		),
		people AS (
		  SELECT aa.period_id, aa.user_id
		    FROM p JOIN assessment_assessees aa ON aa.period_id = p.id
		  UNION ALL
		  SELECT p.id, u.id
		    FROM p JOIN users u ON u.department_id = p.department_id
		     AND u.is_active AND u.deleted_at IS NULL
		   WHERE NOT EXISTS (SELECT 1 FROM assessment_assessees aa WHERE aa.period_id = p.id)
		),
		comps AS (
		  SELECT ac.period_id, ac.competency_id
		    FROM p JOIN assessment_criteria ac ON ac.period_id = p.id
		  UNION
		  SELECT p.id, dcr.competency_id
		    FROM p JOIN dept_competency_requirements dcr ON dcr.department_id = p.department_id
		    JOIN competencies c ON c.id = dcr.competency_id AND c.deleted_at IS NULL
		   WHERE NOT EXISTS (SELECT 1 FROM assessment_criteria ac WHERE ac.period_id = p.id)
		)
		SELECT p.id, p.title, p.status,
		       (SELECT count(*) FROM people x WHERE x.period_id = p.id),
		       (SELECT count(*) FROM comps  x WHERE x.period_id = p.id),
		       (SELECT count(*) FROM assessment_consolidated k WHERE k.period_id = p.id)
		  FROM p
		 ORDER BY p.period_start DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CampaignStat, 0)
	for rows.Next() {
		var c CampaignStat
		if err := rows.Scan(&c.PeriodID, &c.Title, &c.Status,
			&c.Assessees, &c.Criteria, &c.Done); err != nil {
			return nil, err
		}
		c.Expected = c.Assessees * c.Criteria
		out = append(out, c)
	}
	return out, rows.Err()
}

// HiringTrend returns the last 12 months of hires and departures plus the
// headcount at the end of each month. A departure is a card switched off
// (the 1F sync deactivates people who left the feed; HR can switch one off by
// hand). Workers with no hired_at (not every 1F record carries one) are in the
// headcount from the start, never a spike in an arbitrary month.
func (r *Repository) HiringTrend(ctx context.Context) ([]TrendPoint, error) {
	rows, err := r.db.Query(ctx, `
		WITH months AS (
		  SELECT date_trunc('month', now()) - (n || ' months')::interval AS m
		    FROM generate_series(11, 0, -1) AS n
		),
		hires AS (
		  SELECT date_trunc('month', hired_at) AS m, count(*) AS n
		    FROM users
		   WHERE deleted_at IS NULL AND hired_at IS NOT NULL
		   GROUP BY 1
		),
		leaves AS (
		  SELECT date_trunc('month', deactivated_at) AS m, count(*) AS n
		    FROM users
		   WHERE deleted_at IS NULL AND NOT is_active AND deactivated_at IS NOT NULL
		   GROUP BY 1
		)
		SELECT to_char(months.m, 'YYYY-MM'),
		       COALESCE(h.n, 0),
		       COALESCE(l.n, 0),
		       (SELECT count(*) FROM users u
		         WHERE u.deleted_at IS NULL
		           AND (u.hired_at IS NULL OR u.hired_at < months.m + interval '1 month')
		           AND (u.is_active
		                OR (u.deactivated_at IS NOT NULL AND u.deactivated_at >= months.m + interval '1 month')))
		  FROM months
		  LEFT JOIN hires  h ON h.m = months.m
		  LEFT JOIN leaves l ON l.m = months.m
		 ORDER BY months.m`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TrendPoint, 0)
	for rows.Next() {
		var p TrendPoint
		if err := rows.Scan(&p.Month, &p.Hired, &p.Left, &p.Total); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
