package experience

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is a pool or a transaction.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Row is a stored row of work history.
type Row struct {
	ID        uuid.UUID
	SortOrder int
	Source    string
	Entry
}

// Label is a short line for reports: «Company — Position (description)».
func (r Row) Label() string {
	s := r.Company
	if r.Position != "" {
		s += " — " + r.Position
	}
	if r.StartedOn != nil || r.EndedOn != nil {
		layout := "01.2006"
		if r.YearPrecision {
			layout = "2006"
		}
		from, to := "…", "по н.в."
		if r.StartedOn != nil {
			from = r.StartedOn.Format(layout)
		}
		if r.EndedOn != nil {
			to = r.EndedOn.Format(layout)
		}
		s += " [" + from + "–" + to + "]"
	}
	if r.Description != "" {
		d := []rune(r.Description)
		if len(d) > 40 {
			d = append(d[:40], '…')
		}
		s += " (" + string(d) + ")"
	}
	return s
}

// Change is the outcome of re-sorting one person.
type Change struct {
	UserID  uuid.UUID
	Before  []Row // as the card showed them
	After   []Row // as the card will show them
	Basis   Basis
	Reverse bool
	Changed bool // some sort_order is rewritten
	Moved   bool // the card shows the rows in a different order
}

// LoadRows returns a person's rows in the order the card shows them.
func LoadRows(ctx context.Context, db DB, userID uuid.UUID) ([]Row, error) {
	rows, err := db.Query(ctx, `
		SELECT id, sort_order, source, company, coalesce(position, ''), coalesce(description, ''),
		       started_on, ended_on, date_precision = 'year'
		  FROM user_work_experience
		 WHERE user_id = $1
		 ORDER BY sort_order, started_on DESC NULLS LAST, created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.SortOrder, &r.Source, &r.Company, &r.Position, &r.Description,
			&r.StartedOn, &r.EndedOn, &r.YearPrecision); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Plan works out a person's new order without writing it. fromAnswer only
// takes effect while every row is still the questionnaire parser's own: once
// HR or a reviewed import has written a card, its order is the card order.
func Plan(ctx context.Context, db DB, userID uuid.UUID, fromAnswer bool, now time.Time) (*Change, error) {
	rows, err := LoadRows(ctx, db, userID)
	if err != nil {
		return nil, fmt.Errorf("load work history: %w", err)
	}
	entries := make([]Entry, len(rows))
	for i, r := range rows {
		entries[i] = r.Entry
		if r.Source != "form" {
			fromAnswer = false
		}
	}
	res := Order(entries, fromAnswer, now)
	ch := &Change{UserID: userID, Before: rows, Basis: res.Basis, Reverse: res.Reversed}
	for pos, idx := range res.Order {
		r := rows[idx]
		if r.SortOrder != pos {
			ch.Changed = true
		}
		if idx != pos {
			ch.Moved = true
		}
		ch.After = append(ch.After, r)
	}
	return ch, nil
}

// Apply writes the order a Plan worked out: sort_order 0..n-1.
func Apply(ctx context.Context, db DB, ch *Change) error {
	for pos, r := range ch.After {
		if r.SortOrder == pos {
			continue
		}
		if _, err := db.Exec(ctx,
			`UPDATE user_work_experience SET sort_order = $2 WHERE id = $1`, r.ID, pos); err != nil {
			return fmt.Errorf("reorder work history: %w", err)
		}
	}
	return nil
}

// Resort puts a person's stored rows in card order. Use fromAnswer=false
// after HR adds or edits a row: the rest are already in card order.
func Resort(ctx context.Context, db DB, userID uuid.UUID, fromAnswer bool) error {
	ch, err := Plan(ctx, db, userID, fromAnswer, time.Now())
	if err != nil {
		return err
	}
	return Apply(ctx, db, ch)
}
