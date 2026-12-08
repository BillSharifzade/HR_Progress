package profileimport

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hrprogress/internal/experience"
)

// SourceReviewed marks work history written from a reviewed breakdown of the
// questionnaire answer: someone read the free-text answer and split it into
// company, position, period and note by hand, where the parser could only
// guess. A plain re-import leaves these rows alone (they are not the parser's
// own); a re-import with the same reviewed file rewrites them.
const SourceReviewed = "reviewed"

// ReviewedFile is the reviewed breakdown of the «Опыт работы» answers. It
// holds personal data and is kept next to the questionnaire, outside git.
type ReviewedFile struct {
	Rows []ReviewedRow `json:"rows"`
}

// ReviewedRow is one questionnaire row (source_row of form_to_json.py). Name
// repeats the respondent's name as the form has it, so a breakdown can never
// land on the wrong row. No entries means the answer names no prior employer
// («не работал», «первое место работы»).
type ReviewedRow struct {
	Row     int             `json:"row"`
	Name    string          `json:"name"`
	Entries []ReviewedEntry `json:"entries"`
}

// ReviewedEntry is one row of the card, newest first within its person.
type ReviewedEntry struct {
	Company  string `json:"company"`
	Position string `json:"position,omitempty"`
	// From/To are "2018-10" (month) or "2018" (year); To may be "now".
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Note string `json:"note,omitempty"`
}

// reviewedDates is an entry's period as the table stores it.
type reviewedDates struct {
	from, to *time.Time
	year     bool
}

// LoadReviewed reads and checks a reviewed file, keyed by questionnaire row.
func LoadReviewed(path string) (map[int]ReviewedRow, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f ReviewedFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	out := make(map[int]ReviewedRow, len(f.Rows))
	for _, r := range f.Rows {
		if _, dup := out[r.Row]; dup {
			return nil, fmt.Errorf("row %d appears twice", r.Row)
		}
		if strings.TrimSpace(r.Name) == "" {
			return nil, fmt.Errorf("row %d: name is empty", r.Row)
		}
		for i, e := range r.Entries {
			if strings.TrimSpace(e.Company) == "" {
				return nil, fmt.Errorf("row %d (%s), entry %d: company is empty", r.Row, r.Name, i+1)
			}
			if _, err := e.dates(); err != nil {
				return nil, fmt.Errorf("row %d (%s), entry %d (%s): %w", r.Row, r.Name, i+1, e.Company, err)
			}
		}
		out[r.Row] = r
	}
	return out, nil
}

// dates turns From/To into stored dates. Both ends of a period have the same
// precision: a month on one side and a bare year on the other is refused
// rather than guessed at.
func (e ReviewedEntry) dates() (reviewedDates, error) {
	var d reviewedDates
	from, fromYear, err := parseReviewedDate(e.From)
	if err != nil {
		return d, fmt.Errorf("from: %w", err)
	}
	if e.To == "now" {
		if from == nil {
			return d, fmt.Errorf(`to "now" needs a start date`)
		}
		return reviewedDates{from: from, year: fromYear}, nil
	}
	to, toYear, err := parseReviewedDate(e.To)
	if err != nil {
		return d, fmt.Errorf("to: %w", err)
	}
	if from != nil && to != nil && fromYear != toYear {
		return d, fmt.Errorf("from %q and to %q differ in precision", e.From, e.To)
	}
	if from != nil && to != nil && to.Before(*from) {
		return d, fmt.Errorf("to %q is before from %q", e.To, e.From)
	}
	if from == nil && to != nil {
		// An end without a start reads as "по н.в." in reverse; keep it as a
		// one-point period instead.
		from = to
	}
	if from != nil && to == nil {
		// A start alone is a single point («2025»), not an open period: "now"
		// says open explicitly.
		to = from
	}
	return reviewedDates{from: from, to: to, year: fromYear || toYear}, nil
}

func parseReviewedDate(s string) (*time.Time, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false, nil
	}
	if len(s) == 4 {
		y, err := strconv.Atoi(s)
		if err != nil || y < 1950 || y > 2100 {
			return nil, false, fmt.Errorf("bad year %q", s)
		}
		t := time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
		return &t, true, nil
	}
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return nil, false, fmt.Errorf("bad date %q (want YYYY-MM or YYYY)", s)
	}
	return &t, false, nil
}

// writeReviewedExperience stores a reviewed breakdown. The rows are written
// in the reviewed order; the card's own rules still put a job the person
// holds on top and dated rows by date, so a slip in the file cannot show.
func writeReviewedExperience(ctx context.Context, tx pgx.Tx, rv ReviewedRow, answer string, userID uuid.UUID, out *RowOutcome) error {
	entries := make([]experience.Entry, len(rv.Entries))
	periods := make([]reviewedDates, len(rv.Entries))
	for i, e := range rv.Entries {
		d, err := e.dates()
		if err != nil {
			return fmt.Errorf("reviewed %s: %w", e.Company, err)
		}
		periods[i] = d
		entries[i] = experience.Entry{Company: e.Company, Position: e.Position, Description: e.Note,
			StartedOn: d.from, EndedOn: d.to, YearPrecision: d.year}
	}
	for pos, idx := range experience.Order(entries, false, time.Now()).Order {
		e, d := rv.Entries[idx], periods[idx]
		precision := "month"
		if d.year {
			precision = "year"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_work_experience
				(user_id, company, position, started_on, ended_on, description, sort_order, raw_text, source, date_precision)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			userID, strings.TrimSpace(e.Company), nilIfBlank(e.Position), d.from, d.to, nilIfBlank(e.Note),
			pos, nilIfBlank(answer), SourceReviewed, precision); err != nil {
			return fmt.Errorf("reviewed %q: %w", e.Company, err)
		}
		out.Employments++
	}
	return nil
}
