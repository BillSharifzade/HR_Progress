package assessimport

import (
	"fmt"
	"sort"
	"strings"
)

// Report is what a run found and did.
type Report struct {
	DryRun bool
	Sheets int

	Created      []string // accounts created
	AlreadyThere []string // people of plan.create the platform already has
	Replaced     []string // campaigns deleted because of -replace
	Campaigns    []CampaignReport

	// Reviewed by a human before committing: names tied by something weaker
	// than an exact match.
	Matches  []string
	Inactive []string // deactivated employees whose marks are loaded anyway

	Unresolved []string // sheets whose person is not in the platform
	NoCampaign []string // sheets the plan has no campaign for
	Empty      []string // sheets with no mark the platform can hold

	SkippedCompetencies map[string]int // competency not in the catalog → marks left out
	SkippedFeedback     int

	// Problems stop a commit.
	Problems []string

	unknownHeads map[string]bool
	matchSeen    map[string]bool
}

// CampaignReport is one campaign as created.
type CampaignReport struct {
	Title, Period, Status string
	Departments           []string
	Assessees, Criteria   int
	Assessors             []string
	Marks                 map[string]int // by evaluator role
	Feedback              int
	Cells, Final          int
	Divergent             int
	NotFinal              []string
	// Stored is the number of matrix marks the platform itself computed after
	// a commit; -1 in a dry run.
	Stored int
}

func newReport(dryRun bool, sheets int) *Report {
	return &Report{DryRun: dryRun, Sheets: sheets, SkippedCompetencies: map[string]int{},
		unknownHeads: map[string]bool{}, matchSeen: map[string]bool{}}
}

func (r *Report) problem(format string, args ...any) {
	r.Problems = append(r.Problems, fmt.Sprintf(format, args...))
}

func (r *Report) unknownHeadColumn(column string) {
	if r.unknownHeads[column] {
		return
	}
	r.unknownHeads[column] = true
	r.problem("manager column «%s» has no role: add it to head_columns in the plan", column)
}

// noteMatch records a name that was not matched letter for letter, and an
// employee who has since been deactivated.
func (r *Report) noteMatch(where string, ref personRef) {
	if r.matchSeen[where] {
		return
	}
	r.matchSeen[where] = true
	if ref.How != "exact" {
		r.Matches = append(r.Matches, fmt.Sprintf("%-8s %.3f  %s → %s", ref.How, ref.Score, where, ref.FullName))
	}
	if !ref.Active {
		r.Inactive = append(r.Inactive, where+" → "+ref.FullName)
	}
}

func (r *Report) String() string {
	var b strings.Builder
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n--- %s (%d) ---\n", title, len(lines))
		for _, l := range lines {
			fmt.Fprintf(&b, "  %s\n", l)
		}
	}

	fmt.Fprintf(&b, "sheets read: %d\n", r.Sheets)
	section("accounts created", r.Created)
	section("already in the platform, not created", r.AlreadyThere)
	section("campaigns replaced", r.Replaced)

	var people, marks, final int
	for _, c := range r.Campaigns {
		fmt.Fprintf(&b, "\n=== %s ===\n", c.Title)
		fmt.Fprintf(&b, "  period %s, status %s, departments %s\n", c.Period, c.Status, strings.Join(c.Departments, ", "))
		fmt.Fprintf(&b, "  assessees %d, criteria %d, assessors %d", c.Assessees, c.Criteria, len(c.Assessors))
		if len(c.Assessors) > 0 {
			fmt.Fprintf(&b, ": %s", strings.Join(c.Assessors, "; "))
		}
		b.WriteString("\n  marks:")
		n := 0
		for _, role := range []string{"ASSESSOR", "HEAD", "DEPT_HEAD", "DCR_HEAD"} {
			if c.Marks[role] > 0 {
				fmt.Fprintf(&b, " %s=%d", role, c.Marks[role])
				n += c.Marks[role]
			}
		}
		fmt.Fprintf(&b, "  (total %d), comments %d\n", n, c.Feedback)
		fmt.Fprintf(&b, "  matrix marks: %d of %d cells final, %d divergent", c.Final, c.Cells, c.Divergent)
		if blank := c.Assessees*c.Criteria - c.Cells; blank > 0 {
			fmt.Fprintf(&b, ", %d cells have no mark in the workbooks", blank)
		}
		if c.Stored >= 0 {
			fmt.Fprintf(&b, "; stored by the platform: %d", c.Stored)
			if c.Stored != c.Final {
				b.WriteString("  <-- DIFFERS from the expected number")
			}
		}
		b.WriteString("\n")
		for _, l := range c.NotFinal {
			fmt.Fprintf(&b, "  not final: %s\n", l)
		}
		people += c.Assessees
		marks += n
		final += c.Final
	}
	fmt.Fprintf(&b, "\ntotal: %d campaigns, %d assessees, %d marks, %d matrix marks\n",
		len(r.Campaigns), people, marks, final)

	section("names matched other than exactly — check them", r.Matches)
	section("deactivated employees, loaded anyway", r.Inactive)
	section("sheets without any mark the platform holds, skipped", r.Empty)
	section("sheets left out: no campaign", r.NoCampaign)

	if len(r.SkippedCompetencies) > 0 {
		names := make([]string, 0, len(r.SkippedCompetencies))
		total := 0
		for n, c := range r.SkippedCompetencies {
			names = append(names, n)
			total += c
		}
		sort.Strings(names)
		fmt.Fprintf(&b, "\n--- competencies not in the catalog: %d names, %d marks and %d comments left out ---\n",
			len(names), total, r.SkippedFeedback)
		for _, n := range names {
			fmt.Fprintf(&b, "  %3d  %s\n", r.SkippedCompetencies[n], n)
		}
	}

	section("UNRESOLVED people — their sheets are NOT loaded", r.Unresolved)
	section("PROBLEMS — nothing can be committed until these are fixed", r.Problems)
	return b.String()
}
