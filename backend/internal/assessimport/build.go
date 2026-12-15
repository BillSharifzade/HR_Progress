package assessimport

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"hrprogress/internal/competency"
)

// lookups is everything build needs to know about the platform.
type lookups struct {
	// person resolves a name from a workbook to a user.
	person func(name string) (personRef, bool)
	// competencies by folded name.
	competencies map[string]competencyRef
	actor        uuid.UUID
}

type personRef struct {
	ID       uuid.UUID
	FullName string
	Active   bool
	// How the name was tied to the user: "exact", "partial", "fuzzy", "plan".
	How   string
	Score float64
	// Candidates explains a failed lookup.
	Candidates string
}

type competencyRef struct {
	ID    uuid.UUID
	Name  string
	Order int
}

// mark is one row of assessment_scores to write.
type mark struct {
	Competency uuid.UUID
	Role       string
	By         uuid.UUID
	Score      *float64
	Feedback   *string
}

type assesseeBuild struct {
	Ref       personRef
	Sheet     *Sheet
	At        *time.Time
	Assessors []uuid.UUID // who scored this person
	Marks     []mark
}

type campaignBuild struct {
	Def         Campaign
	HeadsOnly   bool
	Start, End  time.Time
	Departments []string    // codes the campaign targets
	Criteria    []uuid.UUID // competencies with at least one mark, catalog order
	Assessors   []personRef // the campaign's assessor group
	Assessees   []*assesseeBuild
}

// assessedAt puts a sheet's date at midday in Dushanbe, so that no time zone
// a reader is in can move it to the day before or after.
func assessedAt(iso string) (*time.Time, error) {
	if iso == "" {
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return nil, fmt.Errorf("date %q is not YYYY-MM-DD", iso)
	}
	t := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.FixedZone("TJT", 5*3600))
	return &t, nil
}

// foldCompetency makes «Лидерские Навыки» and «лидерские навыки» one name.
func foldCompetency(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.ReplaceAll(s, "ё", "е")
}

// roundMark stores a mark the way the column does: one decimal.
func roundMark(v float64) float64 { return math.Round(v*10) / 10 }

// build sorts the sheets into campaigns and turns their cells into marks. It
// reads nothing and writes nothing; whatever stops a sheet from loading is
// put in the report.
func build(f *File, plan *Plan, lk lookups, rep *Report) []*campaignBuild {
	byDept := map[string]*campaignBuild{}
	var out []*campaignBuild
	for _, def := range plan.Campaigns {
		start, end, _ := def.dates()
		c := &campaignBuild{Def: def, Start: start, End: end, Departments: def.Departments}
		out = append(out, c)
		for _, d := range def.Departments {
			byDept[d] = c
		}
	}
	var headsOnly *campaignBuild
	if plan.HeadsOnly != nil {
		start, end, _ := plan.HeadsOnly.dates()
		headsOnly = &campaignBuild{Def: *plan.HeadsOnly, HeadsOnly: true, Start: start, End: end}
		out = append(out, headsOnly)
	}

	assessorCache := map[string]personRef{}
	assessorSeen := map[*campaignBuild]map[uuid.UUID]bool{}
	seen := map[*campaignBuild]map[uuid.UUID]string{}
	criteria := map[*campaignBuild]map[uuid.UUID]bool{}
	targets := map[*campaignBuild]map[string]bool{}

	for i := range f.Sheets {
		sh := &f.Sheets[i]
		where := sh.Department + " / " + sh.Name

		// What the sheet holds, counting only competencies the platform has.
		var hasAssessor, hasHead bool
		for _, row := range sh.Rows {
			_, known := lk.competencies[foldCompetency(row.Competency)]
			if !known {
				if n := len(row.Assessors) + len(row.Heads); n > 0 {
					rep.SkippedCompetencies[row.Competency] += n
				}
				if len(row.Feedback) > 0 {
					rep.SkippedFeedback += len(row.Feedback)
				}
				continue
			}
			hasAssessor = hasAssessor || len(row.Assessors) > 0
			hasHead = hasHead || len(row.Heads) > 0 || len(row.Feedback) > 0
		}

		var c *campaignBuild
		switch {
		case hasAssessor:
			if c = byDept[sh.Department]; c == nil {
				rep.problem("%s: workbook %s belongs to no campaign of the plan", where, sh.Department)
				continue
			}
		case hasHead:
			if c = headsOnly; c == nil {
				rep.NoCampaign = append(rep.NoCampaign, where+" — managers' marks only, and the plan has no heads_only campaign")
				continue
			}
		default:
			rep.Empty = append(rep.Empty, where)
			continue
		}

		ref, ok := lk.person(sh.Name)
		if !ok {
			rep.Unresolved = append(rep.Unresolved, fmt.Sprintf("%s → %s%s", where, c.Def.Title, ref.Candidates))
			continue
		}
		if seen[c] == nil {
			seen[c] = map[uuid.UUID]string{}
			criteria[c] = map[uuid.UUID]bool{}
			targets[c] = map[string]bool{}
			assessorSeen[c] = map[uuid.UUID]bool{}
		}
		if other, dup := seen[c][ref.ID]; dup {
			rep.problem("%s and %s are both %s in «%s»", where, other, ref.FullName, c.Def.Title)
			continue
		}
		seen[c][ref.ID] = where
		targets[c][sh.Department] = true
		rep.noteMatch(where, ref)

		at, err := assessedAt(sh.Date)
		if err != nil {
			rep.problem("%s: %v", where, err)
			continue
		}
		a := &assesseeBuild{Ref: ref, Sheet: sh, At: at}
		scoredBy := map[uuid.UUID]bool{}

		for _, row := range sh.Rows {
			comp, known := lk.competencies[foldCompetency(row.Competency)]
			if !known {
				continue
			}
			wrote := false

			if !c.HeadsOnly {
				for _, name := range sortedKeys(row.Assessors) {
					who, cached := assessorCache[name]
					if !cached {
						var found bool
						if who, found = lk.person(name); !found {
							who = personRef{Candidates: who.Candidates}
						}
						assessorCache[name] = who
						if !found {
							rep.problem("assessor «%s» is not in the platform%s", name, who.Candidates)
						} else {
							rep.noteMatch("assessor "+name, who)
						}
					}
					if who.ID == uuid.Nil {
						continue
					}
					if who.ID == ref.ID {
						rep.problem("%s: is listed as their own assessor", where)
						continue
					}
					v := roundMark(row.Assessors[name])
					a.Marks = append(a.Marks, mark{Competency: comp.ID, Role: "ASSESSOR", By: who.ID, Score: &v})
					wrote = true
					if !scoredBy[who.ID] {
						scoredBy[who.ID] = true
						a.Assessors = append(a.Assessors, who.ID)
					}
					if !assessorSeen[c][who.ID] {
						assessorSeen[c][who.ID] = true
						c.Assessors = append(c.Assessors, who)
					}
				}
			}

			// One row per evaluator role: a mark, a comment, or both.
			byRole := map[string]*mark{}
			var roles []string
			slot := func(column string) *mark {
				role, ok := plan.headRole(column)
				if !ok {
					rep.unknownHeadColumn(column)
					return nil
				}
				m := byRole[role]
				if m == nil {
					m = &mark{Competency: comp.ID, Role: role, By: lk.actor}
					byRole[role] = m
					roles = append(roles, role)
				}
				return m
			}
			for _, column := range sortedKeys(row.Heads) {
				m := slot(column)
				if m == nil {
					continue
				}
				if m.Score != nil {
					rep.problem("%s: «%s» has two marks for the role %s", where, row.Competency, m.Role)
					continue
				}
				v := roundMark(row.Heads[column])
				m.Score = &v
			}
			for _, column := range sortedKeys(row.Feedback) {
				m := slot(column)
				if m == nil {
					continue
				}
				text := strings.TrimSpace(row.Feedback[column])
				if m.Feedback != nil {
					text = *m.Feedback + "\n" + text
				}
				m.Feedback = &text
			}
			sort.Strings(roles)
			for _, role := range roles {
				a.Marks = append(a.Marks, *byRole[role])
				wrote = true
			}
			if wrote {
				criteria[c][comp.ID] = true
			}
		}

		for _, m := range a.Marks {
			if m.Score != nil && (*m.Score < 0 || *m.Score > 10) {
				rep.problem("%s: mark %.1f is outside 0–10", where, *m.Score)
			}
		}
		c.Assessees = append(c.Assessees, a)
	}

	// Criteria in catalog order; targets for the campaign that has none set.
	for _, c := range out {
		var refs []competencyRef
		for _, ref := range lk.competencies {
			if criteria[c][ref.ID] {
				refs = append(refs, ref)
			}
		}
		sort.Slice(refs, func(i, j int) bool {
			if refs[i].Order != refs[j].Order {
				return refs[i].Order < refs[j].Order
			}
			return refs[i].Name < refs[j].Name
		})
		for _, ref := range refs {
			c.Criteria = append(c.Criteria, ref.ID)
		}
		if c.HeadsOnly {
			c.Departments = sortedKeys(targets[c])
		}
	}
	return out
}

// outcome is what the platform's own rule makes of a campaign's marks.
type outcome struct {
	Cells, Final, Divergent int
	// NotFinal lists the cells a required assessor left empty.
	NotFinal []string
}

// consolidate applies competency.Consolidate to a campaign as built, so a dry
// run can say what the matrix will hold before anything is written.
func consolidate(c *campaignBuild, compName map[uuid.UUID]string, assessorName map[uuid.UUID]string) outcome {
	var out outcome
	for _, a := range c.Assessees {
		cells := map[uuid.UUID][]competency.MarkRow{}
		var order []uuid.UUID
		for _, m := range a.Marks {
			if m.Score == nil {
				continue
			}
			if _, ok := cells[m.Competency]; !ok {
				order = append(order, m.Competency)
			}
			by := m.By
			cells[m.Competency] = append(cells[m.Competency], competency.MarkRow{Role: m.Role, UserID: &by, Score: *m.Score})
		}
		for _, comp := range order {
			res := competency.Consolidate(competency.CellInput{Rows: cells[comp], RequiredAssessors: a.Assessors})
			out.Cells++
			if res.Divergent && res.Final {
				out.Divergent++
			}
			if res.Final {
				out.Final++
				continue
			}
			scored := map[uuid.UUID]bool{}
			for _, r := range cells[comp] {
				if r.Role == "ASSESSOR" {
					scored[*r.UserID] = true
				}
			}
			var missing []string
			for _, id := range a.Assessors {
				if !scored[id] {
					missing = append(missing, assessorName[id])
				}
			}
			out.NotFinal = append(out.NotFinal, fmt.Sprintf("%s — «%s»: no mark from %s",
				a.Ref.FullName, compName[comp], strings.Join(missing, ", ")))
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
