package competency

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrNotParticipant       = errors.New("user is not a participant in this period")
	ErrRoleNotInParticipant = errors.New("user is not a participant in this role")
	ErrParticipantsLocked   = errors.New("participants are locked for this period")
)

// ListParticipants returns all participants assigned to a period with the
// user's display info (username + full_name) so the UI can render them.
func (r *Repository) ListParticipants(ctx context.Context, periodID uuid.UUID) ([]Participant, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ap.id, ap.period_id, ap.user_id, ap.role, ap.added_at,
		       u.username, u.full_name
		  FROM assessment_participants ap
		  JOIN users u ON u.id = ap.user_id
		 WHERE ap.period_id = $1
		 ORDER BY ap.role, u.full_name`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Participant, 0)
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.ID, &p.PeriodID, &p.UserID, &p.Role, &p.AddedAt,
			&p.UserName, &p.FullName); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddParticipants inserts the given (user, role) pairs in one tx.
// Returns ErrParticipantsLocked if the period already has participants —
// the list is fixed at first-fill (locked-in policy).
func (r *Repository) AddParticipants(ctx context.Context, periodID uuid.UUID, parts []ParticipantInput) error {
	if len(parts) == 0 {
		return errors.New("no participants supplied")
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM assessment_participants WHERE period_id = $1`,
		periodID,
	).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return ErrParticipantsLocked
	}

	for _, p := range parts {
		_, err := tx.Exec(ctx, `
			INSERT INTO assessment_participants (period_id, user_id, role)
			VALUES ($1, $2, $3)
			ON CONFLICT (period_id, user_id, role) DO NOTHING`,
			periodID, p.UserID, p.Role)
		if err != nil {
			return fmt.Errorf("insert participant (%s, %s): %w", p.UserID, p.Role, err)
		}
	}
	return tx.Commit(ctx)
}

// AssessorParticipants returns the user_ids of every ASSESSOR-group
// participant in a period.
func (r *Repository) AssessorParticipants(ctx context.Context, periodID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `
		SELECT user_id FROM assessment_participants
		 WHERE period_id = $1 AND role = 'ASSESSOR'`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// UpsertScoreFor a specific user. Sets user_id and assessed_by. autoInterp is
// the system-suggested interpretation snapshot at save time (FR-AS7.2 rule 24).
func (r *Repository) UpsertScoreFor(ctx context.Context, periodID, employeeID, competencyID, userID uuid.UUID, role string, score *float64, feedback, autoInterp *string) (Score, error) {
	var s Score
	err := r.db.QueryRow(ctx, `
		INSERT INTO assessment_scores
		    (period_id, employee_id, competency_id, assessor_role, user_id, score, feedback, auto_interpretation, assessed_by, assessed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $5, now())
		ON CONFLICT (period_id, employee_id, competency_id, user_id, assessor_role)
		  WHERE user_id IS NOT NULL
		  DO UPDATE SET score               = EXCLUDED.score,
		                feedback            = EXCLUDED.feedback,
		                auto_interpretation = EXCLUDED.auto_interpretation,
		                assessed_by         = EXCLUDED.assessed_by,
		                assessed_at         = EXCLUDED.assessed_at
		RETURNING id, period_id, employee_id, competency_id, assessor_role,
		          score, feedback, auto_interpretation, assessed_by, assessed_at, updated_at`,
		periodID, employeeID, competencyID, role, userID, score, feedback, autoInterp,
	).Scan(&s.ID, &s.PeriodID, &s.EmployeeID, &s.CompetencyID, &s.AssessorRole,
		&s.Score, &s.Feedback, &s.AutoInterpretation, &s.AssessedBy, &s.AssessedAt, &s.UpdatedAt)
	return s, err
}

// ListConsolidated returns all finalized consolidated rows for a period.
func (r *Repository) ListConsolidated(ctx context.Context, periodID uuid.UUID) ([]ConsolidatedScore, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, period_id, employee_id, competency_id, avg_score, finalized_at
		  FROM assessment_consolidated
		 WHERE period_id = $1`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ConsolidatedScore, 0)
	for rows.Next() {
		var c ConsolidatedScore
		if err := rows.Scan(&c.ID, &c.PeriodID, &c.EmployeeID, &c.CompetencyID,
			&c.AvgScore, &c.FinalizedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MyScoresIn returns the scores this user has saved in a period (across all
// workers / competencies they're scoring).
func (r *Repository) MyScoresIn(ctx context.Context, periodID, userID uuid.UUID) ([]Score, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, period_id, employee_id, competency_id, assessor_role,
		       score, feedback, auto_interpretation, assessed_by, assessed_at, updated_at
		  FROM assessment_scores
		 WHERE period_id = $1 AND user_id = $2
		 ORDER BY employee_id, competency_id`, periodID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Score, 0)
	for rows.Next() {
		var s Score
		if err := rows.Scan(&s.ID, &s.PeriodID, &s.EmployeeID, &s.CompetencyID, &s.AssessorRole,
			&s.Score, &s.Feedback, &s.AutoInterpretation, &s.AssessedBy, &s.AssessedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListUsersWithRole returns active users who hold a given system role
// (HR_ADMIN, ASSESSOR, etc.). Used to populate participant pickers.
func (r *Repository) ListUsersWithRole(ctx context.Context, role string) ([]Employee, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT u.id, u.full_name, u.grade_id, g.name, g.level
		  FROM users u
		  JOIN user_roles ur ON ur.user_id = u.id
		  LEFT JOIN grades g ON g.id = u.grade_id
		 WHERE ur.role::text = $1
		   AND u.deleted_at IS NULL
		   AND u.is_active = true
		 ORDER BY u.full_name`, strings.ToUpper(role))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Employee, 0)
	for rows.Next() {
		var e Employee
		if err := rows.Scan(&e.ID, &e.FullName, &e.GradeID, &e.GradeName, &e.GradeLevel); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
