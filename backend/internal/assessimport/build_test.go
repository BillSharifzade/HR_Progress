package assessimport

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The people and marks below are invented.

type fixture struct {
	people map[string]personRef
	comps  map[string]competencyRef
	actor  uuid.UUID
}

func newFixture(names ...string) *fixture {
	fx := &fixture{people: map[string]personRef{}, comps: map[string]competencyRef{}, actor: uuid.New()}
	for _, n := range names {
		fx.people[n] = personRef{ID: uuid.New(), FullName: n, Active: true, How: "exact", Score: 1}
	}
	for i, n := range []string{"Коммуникация", "Лидерские навыки"} {
		fx.comps[foldCompetency(n)] = competencyRef{ID: uuid.New(), Name: n, Order: (i + 1) * 10}
	}
	return fx
}

func (fx *fixture) lookups() lookups {
	return lookups{
		person: func(name string) (personRef, bool) {
			p, ok := fx.people[name]
			return p, ok
		},
		competencies: fx.comps,
		actor:        fx.actor,
	}
}

func testPlan() *Plan {
	return &Plan{
		Actor:     "admin",
		Status:    statusAdminReview,
		Campaigns: []Campaign{{Title: "Отдел А", Departments: []string{"А"}, Start: "2026-03-10", End: "2026-03-11"}},
		HeadsOnly: &Campaign{Title: "Руководители", Start: "2026-03-01", End: "2026-04-30"},
	}
}

func TestBuildRoutesSheetsAndWritesMarks(t *testing.T) {
	fx := newFixture("Иванов Иван", "Петров Пётр", "Сидорова Анна", "Орлов Олег", "Белова Вера")
	f := &File{Sheets: []Sheet{
		{Department: "А", Name: "Иванов Иван", Date: "2026-03-10", Rows: []Row{
			{Competency: "Коммуникация",
				Assessors: map[string]float64{"Орлов Олег": 7, "Белова Вера": 2.3333},
				Heads:     map[string]float64{"Рук Отд": 6},
				Feedback:  map[string]string{"Рук Отд": " говорит ясно "}},
			// The sheet's own spelling of a catalog name.
			{Competency: "Лидерские  Навыки", Assessors: map[string]float64{"Орлов Олег": 5}},
			// Not in the catalog: left out and counted.
			{Competency: "Знание 1С", Heads: map[string]float64{"Рук Отд": 9}, Feedback: map[string]string{"Рук Отд": "x"}},
		}},
		{Department: "А", Name: "Петров Пётр", Rows: []Row{
			{Competency: "Коммуникация", Heads: map[string]float64{"Рук Отд": 4, "Рук Дпт": 8}},
		}},
		{Department: "А", Name: "Сидорова Анна", Rows: []Row{{Competency: "Коммуникация"}}},
	}}
	rep := newReport(true, len(f.Sheets))
	got := build(f, testPlan(), fx.lookups(), rep)

	if len(rep.Problems) != 0 {
		t.Fatalf("unexpected problems: %v", rep.Problems)
	}
	main, heads := got[0], got[1]
	if len(main.Assessees) != 1 || main.Assessees[0].Ref.FullName != "Иванов Иван" {
		t.Fatalf("main campaign assessees = %+v", main.Assessees)
	}
	if len(heads.Assessees) != 1 || heads.Assessees[0].Ref.FullName != "Петров Пётр" {
		t.Fatalf("heads-only campaign assessees = %+v", heads.Assessees)
	}
	if len(rep.Empty) != 1 || !strings.Contains(rep.Empty[0], "Сидорова") {
		t.Errorf("empty sheets = %v", rep.Empty)
	}
	if rep.SkippedCompetencies["Знание 1С"] != 1 || rep.SkippedFeedback != 1 {
		t.Errorf("skipped = %v, feedback %d", rep.SkippedCompetencies, rep.SkippedFeedback)
	}

	a := main.Assessees[0]
	if a.At == nil || a.At.UTC().Format("2006-01-02 15:04") != "2026-03-10 07:00" {
		t.Errorf("assessed at = %v, want midday in Dushanbe", a.At)
	}
	if len(a.Assessors) != 2 || len(main.Assessors) != 2 {
		t.Errorf("assessors: of the person %d, of the campaign %d; want 2 and 2", len(a.Assessors), len(main.Assessors))
	}
	if len(main.Criteria) != 2 {
		t.Errorf("criteria = %d, want the two catalog competencies", len(main.Criteria))
	}
	var rounded, head bool
	for _, m := range a.Marks {
		switch {
		case m.Role == "ASSESSOR" && m.By == fx.people["Белова Вера"].ID:
			rounded = *m.Score == 2.3
		case m.Role == "HEAD":
			head = m.By == fx.actor && *m.Score == 6 && m.Feedback != nil && *m.Feedback == "говорит ясно"
		}
	}
	if !rounded {
		t.Error("2.3333 was not stored as 2.3")
	}
	if !head {
		t.Error("the section head's mark should be one row under the actor, with its comment")
	}

	// Managers' marks alone are final; nobody is awaited.
	if len(heads.Assessors) != 0 || len(heads.Assessees[0].Assessors) != 0 {
		t.Error("the heads-only campaign must have no assessors")
	}
	res := consolidate(heads, nil, nil)
	if res.Cells != 1 || res.Final != 1 {
		t.Errorf("heads-only outcome = %+v, want one final cell", res)
	}
	if heads.Departments[0] != "А" {
		t.Errorf("heads-only targets = %v", heads.Departments)
	}
}

func TestConsolidateReportsTheMissingAssessor(t *testing.T) {
	fx := newFixture("Иванов Иван", "Петров Пётр", "Орлов Олег", "Белова Вера")
	f := &File{Sheets: []Sheet{{Department: "А", Name: "Иванов Иван", Rows: []Row{
		// The assessors are one voice (their average, 2); the section head
		// is another, and it is more than 4 away.
		{Competency: "Коммуникация", Assessors: map[string]float64{"Орлов Олег": 3, "Белова Вера": 1},
			Heads: map[string]float64{"Рук Отд": 8}},
		{Competency: "Лидерские навыки", Assessors: map[string]float64{"Орлов Олег": 5}},
	}}}}
	rep := newReport(true, 1)
	got := build(f, testPlan(), fx.lookups(), rep)

	names := map[uuid.UUID]string{}
	for n, p := range fx.people {
		names[p.ID] = n
	}
	comps := map[uuid.UUID]string{}
	for _, c := range fx.comps {
		comps[c.ID] = c.Name
	}
	res := consolidate(got[0], comps, names)
	if res.Cells != 2 || res.Final != 1 || res.Divergent != 1 {
		t.Fatalf("outcome = %+v, want 2 cells, 1 final and divergent (2 against 8)", res)
	}
	if len(res.NotFinal) != 1 || !strings.Contains(res.NotFinal[0], "Белова Вера") ||
		!strings.Contains(res.NotFinal[0], "Лидерские навыки") {
		t.Errorf("not final = %v", res.NotFinal)
	}
}

func TestBuildRefusesWhatItCannotPlace(t *testing.T) {
	fx := newFixture("Иванов Иван", "Орлов Олег")
	plan := testPlan()
	plan.HeadsOnly = nil
	f := &File{Sheets: []Sheet{
		// Unknown person.
		{Department: "А", Name: "Никто Некто", Rows: []Row{{Competency: "Коммуникация", Assessors: map[string]float64{"Орлов Олег": 5}}}},
		// Workbook outside the plan.
		{Department: "Б", Name: "Иванов Иван", Rows: []Row{{Competency: "Коммуникация", Assessors: map[string]float64{"Орлов Олег": 5}}}},
		// Managers only, and the plan has nowhere to put them.
		{Department: "А", Name: "Иванов Иван", Rows: []Row{{Competency: "Коммуникация", Heads: map[string]float64{"Рук Отд": 5}}}},
		// Own assessor; unknown assessor; a column with no role; two columns on one role.
		{Department: "А", Name: "Орлов Олег", Rows: []Row{
			{Competency: "Коммуникация", Assessors: map[string]float64{"Орлов Олег": 5, "Чужой Человек": 5},
				Heads: map[string]float64{"Рук": 3}},
		}},
	}}
	rep := newReport(true, len(f.Sheets))
	got := build(f, plan, fx.lookups(), rep)

	if len(rep.Unresolved) != 1 || len(rep.NoCampaign) != 1 {
		t.Errorf("unresolved = %v, no campaign = %v", rep.Unresolved, rep.NoCampaign)
	}
	all := strings.Join(rep.Problems, "\n")
	for _, want := range []string{"belongs to no campaign", "their own assessor", "«Чужой Человек» is not in the platform", "«Рук» has no role"} {
		if !strings.Contains(all, want) {
			t.Errorf("problems lack %q:\n%s", want, all)
		}
	}
	if n := len(got[0].Assessees[0].Marks); n != 0 {
		t.Errorf("no mark of that sheet can be written, got %d", n)
	}

	// Two columns that resolve to one role cannot both hold a mark.
	plan.HeadColumns = map[string]string{"Рук": "HEAD"}
	f = &File{Sheets: []Sheet{{Department: "А", Name: "Иванов Иван", Rows: []Row{
		{Competency: "Коммуникация", Assessors: map[string]float64{"Орлов Олег": 5}, Heads: map[string]float64{"Рук": 3, "Рук Отд": 4}},
	}}}}
	rep = newReport(true, 1)
	build(f, plan, fx.lookups(), rep)
	if len(rep.Problems) != 1 || !strings.Contains(rep.Problems[0], "two marks for the role HEAD") {
		t.Errorf("problems = %v", rep.Problems)
	}
}

func TestBuildRefusesOnePersonTwiceInACampaign(t *testing.T) {
	fx := newFixture("Иванов Иван", "Орлов Олег")
	fx.people["Иванов И."] = fx.people["Иванов Иван"]
	row := []Row{{Competency: "Коммуникация", Assessors: map[string]float64{"Орлов Олег": 5}}}
	f := &File{Sheets: []Sheet{
		{Department: "А", Name: "Иванов Иван", Rows: row},
		{Department: "А", Name: "Иванов И.", Rows: row},
	}}
	rep := newReport(true, 2)
	got := build(f, testPlan(), fx.lookups(), rep)
	if len(rep.Problems) != 1 || len(got[0].Assessees) != 1 {
		t.Errorf("problems = %v, assessees = %d", rep.Problems, len(got[0].Assessees))
	}
}
