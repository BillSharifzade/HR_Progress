// Package assessimport loads the results of an assessment held outside the
// platform — the «индивидуальные оценки» workbooks ДЧР keeps, one sheet per
// employee — as campaigns with their assessees, assessors and marks.
//
// The workbooks are turned into JSON by scripts/assessment_to_json.py. What
// they cannot say — which campaigns to create, how a name is spelled in the
// platform, who has to be created first — comes from a plan file written for
// the run. Both hold personal data and stay out of git.
package assessimport

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// File is the converter's output.
type File struct {
	Sheets []Sheet `json:"sheets"`
}

// Sheet is one employee's sheet.
type Sheet struct {
	File       string `json:"file"`
	Department string `json:"department"` // the workbook's prefix: «ДИТ», «ФЭД» …
	Sheet      string `json:"sheet"`
	Name       string `json:"name"`
	Unit       string `json:"unit"`
	Date       string `json:"date"`      // ISO, empty when the sheet names none
	DateText   string `json:"date_text"` // what the sheet says instead
	Note       string `json:"note"`
	Rows       []Row  `json:"rows"`
}

// Row is one competency of a sheet. Assessors is keyed by the assessor's name
// as the header spells it; Heads and Feedback by the manager column («Рук Отд»,
// «Рук Дпт», «Рук ДЧР», «Рук»).
type Row struct {
	Competency string             `json:"competency"`
	Assessors  map[string]float64 `json:"assessors"`
	Heads      map[string]float64 `json:"heads"`
	Feedback   map[string]string  `json:"feedback"`
}

// Plan says how a set of workbooks becomes campaigns.
type Plan struct {
	// Actor is the username of the HR admin the campaigns are created by and
	// the managers' marks are recorded under — the same way the platform
	// stores a mark HR enters on a manager's behalf.
	Actor string `json:"actor"`
	// Status the campaigns are created in. «admin_review» (the default) leaves
	// confirmation and publication to HR, so employees see nothing until then.
	Status string `json:"status"`
	// Campaigns take the sheets that carry assessors' marks, by workbook.
	Campaigns []Campaign `json:"campaigns"`
	// HeadsOnly takes the sheets with managers' marks and no assessor's. It
	// has no assessors, so a manager's mark alone makes a cell final; in a
	// campaign with assessors such a person would wait for them forever.
	// Without it those sheets are skipped.
	HeadsOnly *Campaign `json:"heads_only"`
	// HeadColumns maps a manager column onto the platform's evaluator role.
	// «Рук Отд», «Рук Дпт» and «Рук ДЧР» are known; anything else must be
	// listed here.
	HeadColumns map[string]string `json:"head_columns"`
	// Names maps a spelling used in the workbooks onto the full name the
	// platform has, where the matcher cannot tell on its own.
	Names map[string]string `json:"names"`
	// Create lists people who are in no HR system and need an account first.
	Create []NewPerson `json:"create"`
	// Skip names sheets to leave out on purpose. A sheet with marks whose
	// person cannot be found otherwise stops the commit.
	Skip []string `json:"skip"`
}

// Campaign is one campaign to create.
type Campaign struct {
	Title string `json:"title"`
	// Departments are the workbook prefixes whose sheets belong here; they
	// are also the departments the campaign targets.
	Departments []string `json:"departments"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
}

// NewPerson is an account to create before matching.
type NewPerson struct {
	Name       string   `json:"name"`
	Department string   `json:"department"` // code; empty leaves the person unplaced
	Roles      []string `json:"roles"`
	// NotInSync must give the reason when 1F does list this person and the
	// sync still never brings them in (their company is on its ignore list).
	// Without it, a person 1F plausibly holds is not created.
	NotInSync string `json:"not_in_sync"`
}

const (
	statusDraft       = "draft"
	statusAdminReview = "admin_review"
)

var knownHeadColumns = map[string]string{
	"Рук Отд": "HEAD",
	"Рук Дпт": "DEPT_HEAD",
	"Рук ДЧР": "DCR_HEAD",
}

// LoadFile reads the converter's JSON.
func LoadFile(path string) (*File, error) {
	var f File
	if err := readJSON(path, &f); err != nil {
		return nil, err
	}
	if len(f.Sheets) == 0 {
		return nil, fmt.Errorf("%s holds no sheets", path)
	}
	return &f, nil
}

// LoadPlan reads and checks a plan.
func LoadPlan(path string) (*Plan, error) {
	var p Plan
	if err := readJSON(path, &p); err != nil {
		return nil, err
	}
	if strings.TrimSpace(p.Actor) == "" {
		return nil, fmt.Errorf("plan: actor is empty")
	}
	switch p.Status {
	case "":
		p.Status = statusAdminReview
	case statusDraft, statusAdminReview:
	default:
		return nil, fmt.Errorf("plan: status %q: only %q or %q — confirming and publishing are HR's steps in the platform",
			p.Status, statusDraft, statusAdminReview)
	}
	all := append([]Campaign{}, p.Campaigns...)
	if p.HeadsOnly != nil {
		all = append(all, *p.HeadsOnly)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("plan: no campaigns")
	}
	titles, depts := map[string]bool{}, map[string]string{}
	for i, c := range all {
		if strings.TrimSpace(c.Title) == "" {
			return nil, fmt.Errorf("plan: campaign %d has no title", i+1)
		}
		if titles[c.Title] {
			return nil, fmt.Errorf("plan: two campaigns are titled %q", c.Title)
		}
		titles[c.Title] = true
		start, end, err := c.dates()
		if err != nil {
			return nil, fmt.Errorf("plan: campaign %q: %w", c.Title, err)
		}
		if end.Before(start) {
			return nil, fmt.Errorf("plan: campaign %q ends before it starts", c.Title)
		}
	}
	for _, c := range p.Campaigns {
		if len(c.Departments) == 0 {
			return nil, fmt.Errorf("plan: campaign %q lists no departments", c.Title)
		}
		for _, d := range c.Departments {
			if other, dup := depts[d]; dup {
				return nil, fmt.Errorf("plan: department %s is in both %q and %q", d, other, c.Title)
			}
			depts[d] = c.Title
		}
	}
	for col, role := range p.HeadColumns {
		switch role {
		case "HEAD", "DEPT_HEAD", "DCR_HEAD":
		default:
			return nil, fmt.Errorf("plan: head column %q: role %q is not HEAD, DEPT_HEAD or DCR_HEAD", col, role)
		}
	}
	for _, n := range p.Create {
		if len(strings.Fields(n.Name)) < 2 {
			return nil, fmt.Errorf("plan: create %q: need at least a surname and a given name", n.Name)
		}
	}
	return &p, nil
}

func (c Campaign) dates() (start, end time.Time, err error) {
	if start, err = time.Parse(time.DateOnly, c.Start); err != nil {
		return start, end, fmt.Errorf("start %q is not YYYY-MM-DD", c.Start)
	}
	if end, err = time.Parse(time.DateOnly, c.End); err != nil {
		return start, end, fmt.Errorf("end %q is not YYYY-MM-DD", c.End)
	}
	return start, end, nil
}

// headRole resolves a manager column to an evaluator role.
func (p *Plan) headRole(column string) (string, bool) {
	if r, ok := p.HeadColumns[column]; ok {
		return r, true
	}
	r, ok := knownHeadColumns[column]
	return r, ok
}

func readJSON(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}
