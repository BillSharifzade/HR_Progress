package competency

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

// id gives a readable, ordered uuid.
func id(n int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", n))
}

func day(d int) time.Time { return time.Date(2026, 4, d, 0, 0, 0, 0, time.UTC) }

func mk(emp, period, comp int, score float64, on int) assessorMark {
	return assessorMark{EmployeeID: id(emp), PeriodID: id(period), CompetencyID: id(comp), Score: score, On: day(on)}
}

// People of different campaigns are ranked together, lowest mean first, and
// the mean is taken over all marks rather than over per-competency means.
func TestRankPeople_AcrossCampaigns(t *testing.T) {
	got := rankPeople([]assessorMark{
		mk(1, 100, 1, 8, 1), mk(1, 100, 2, 6, 1),
		mk(2, 200, 1, 2, 1), mk(2, 200, 1, 3, 1), mk(2, 200, 2, 7, 1), // 12/3 = 4
		mk(3, 100, 1, 5, 1),
	})
	want := []struct {
		user, period int
		avg          float64
	}{{2, 200, 4}, {3, 100, 5}, {1, 100, 7}}
	if len(got) != len(want) {
		t.Fatalf("ranked %d people, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].UserID != id(w.user) || got[i].PeriodID != id(w.period) || !near(got[i].Avg, w.avg) {
			t.Errorf("place %d = %+v, want user %d campaign %d mean %v", i+1, got[i], w.user, w.period, w.avg)
		}
	}
}

func TestRankPeople_TiesAreStable(t *testing.T) {
	marks := []assessorMark{mk(3, 1, 1, 5, 1), mk(1, 1, 1, 5, 1), mk(2, 1, 1, 5, 1)}
	for run := 0; run < 20; run++ {
		for i, p := range rankPeople(marks) {
			if p.UserID != id(i+1) {
				t.Fatalf("run %d: place %d is %v", run, i+1, p.UserID)
			}
		}
	}
}

func TestLatestOnly(t *testing.T) {
	got := rankPeople(latestOnly([]assessorMark{
		mk(1, 100, 1, 2, 1), mk(1, 100, 2, 2, 1),
		mk(1, 200, 1, 9, 20), // assessed again later: only this counts
		mk(2, 100, 1, 4, 1),
	}))
	if len(got) != 2 || got[1].UserID != id(1) || got[1].PeriodID != id(200) || !near(got[1].Avg, 9) {
		t.Fatalf("got %+v, want person 1 once with 9 from campaign 200", got)
	}
}

func TestCutGroups(t *testing.T) {
	for _, c := range []struct {
		people, size int
		want         []int
	}{
		{0, 12, nil}, {5, 12, []int{5}}, {12, 12, []int{12}}, {75, 12, []int{12, 12, 12, 12, 12, 12, 3}},
		{7, 3, []int{3, 3, 1}}, {13, 0, []int{12, 1}},
	} {
		list := make([]rankedPerson, c.people)
		for i := range list {
			list[i] = rankedPerson{UserID: id(i + 1)}
		}
		var sizes []int
		next := 1
		for _, g := range cutGroups(list, c.size) {
			sizes = append(sizes, len(g))
			for _, p := range g {
				if p.UserID != id(next) {
					t.Fatalf("%d by %d: order broken at %d", c.people, c.size, next)
				}
				next++
			}
		}
		if fmt.Sprint(sizes) != fmt.Sprint(c.want) {
			t.Errorf("%d by %d = %v, want %v", c.people, c.size, sizes, c.want)
		}
	}
}

func TestGroupStats(t *testing.T) {
	marks := []assessorMark{
		mk(1, 1, 10, 2, 1), mk(1, 1, 10, 4, 1), mk(2, 1, 10, 9, 1), // mean 5, 2…9
		mk(1, 1, 20, 1, 1), mk(2, 1, 20, 3, 1), // mean 2, 1…3
		mk(1, 1, 30, 8, 1), mk(2, 1, 30, 8, 1), // mean 8
		mk(3, 1, 20, 10, 1), // not in the group
	}
	stats := groupStats(marks, map[uuid.UUID]bool{id(1): true, id(2): true})
	want := []competencyStat{{id(20), 2, 1, 3}, {id(10), 5, 2, 9}, {id(30), 8, 8, 8}}
	if fmt.Sprint(stats) != fmt.Sprint(want) {
		t.Fatalf("stats = %v, want %v", stats, want)
	}
	strength, zones := strengthAndZones(stats)
	if strength == nil || strength.CompetencyID != id(30) {
		t.Errorf("strong side = %v, want 30", strength)
	}
	// Two zones, not three: the strong side is not a development zone.
	if len(zones) != 2 || zones[0].CompetencyID != id(20) || zones[1].CompetencyID != id(10) {
		t.Errorf("zones = %v, want 20 then 10", zones)
	}
	if s, z := strengthAndZones(nil); s != nil || z != nil {
		t.Errorf("empty group: %v %v", s, z)
	}
}

func TestGroupsStale(t *testing.T) {
	marks := []assessorMark{
		mk(1, 1, 10, 2, 1), mk(1, 1, 20, 3, 1), mk(1, 1, 30, 3, 1), // mean 2.666…, stored as 2.67
		mk(2, 1, 10, 6, 1), mk(2, 1, 20, 6, 1), mk(2, 1, 30, 6, 1),
	}
	comp := func(c int, v float64) GroupCompetency {
		return GroupCompetency{CompetencyID: id(c), AvgScore: v, MinScore: v, MaxScore: v}
	}
	one := LearningGroup{Members: []GroupMember{{UserID: id(1), AvgScore: 2.67}},
		Competencies: []GroupCompetency{comp(10, 2), comp(20, 3), comp(30, 3)}}
	two := LearningGroup{Members: []GroupMember{{UserID: id(2), AvgScore: 6}},
		Competencies: []GroupCompetency{comp(10, 6), comp(20, 6), comp(30, 6)}}
	groups := []LearningGroup{one, two}

	if groupsStale(groups, marks) {
		t.Error("unchanged data is stale")
	}
	changed := append([]assessorMark{}, marks...)
	changed[0].Score = 5
	if !groupsStale(groups, changed) {
		t.Error("a corrected mark is not noticed")
	}
	// Two corrections that cancel out leave the mean alone but not the zones.
	swapped := append([]assessorMark{}, marks...)
	swapped[0].Score, swapped[1].Score = 3, 2
	if !groupsStale(groups, swapped) {
		t.Error("corrections that cancel out are not noticed")
	}
	if !groupsStale(groups, append(append([]assessorMark{}, marks...), mk(3, 1, 10, 4, 1))) {
		t.Error("a new assessee is not noticed")
	}
	if !groupsStale(groups, marks[:3]) {
		t.Error("a removed assessee is not noticed")
	}
}
