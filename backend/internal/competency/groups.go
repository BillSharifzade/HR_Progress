package competency

import (
	"math"
	"sort"
	"time"

	"github.com/google/uuid"
)

// The grouping engine (FR-AS13): pure calculation, no database. Only assessor
// marks take part; managers' marks never do.

const (
	defaultGroupSize = 12
	maxDevZones      = 3
)

// assessorMark is one assessor's mark of one competency.
type assessorMark struct {
	EmployeeID   uuid.UUID
	PeriodID     uuid.UUID
	CompetencyID uuid.UUID
	Score        float64
	// On is the day of the assessment, or the last day of the campaign when
	// the mark carries no date.
	On time.Time
}

type rankedPerson struct {
	UserID   uuid.UUID
	PeriodID uuid.UUID // the campaign the mean came from
	Avg      float64
}

type competencyStat struct {
	CompetencyID  uuid.UUID
	Avg, Min, Max float64
}

// latestOnly keeps one campaign per person: the one they were assessed in
// last. Someone assessed twice within a set counts once, as they are now.
func latestOnly(marks []assessorMark) []assessorMark {
	type pick struct {
		period uuid.UUID
		on     time.Time
	}
	last := map[uuid.UUID]pick{}
	for _, m := range marks {
		cur, seen := last[m.EmployeeID]
		if !seen || m.On.After(cur.on) || (m.On.Equal(cur.on) && m.PeriodID.String() > cur.period.String()) {
			last[m.EmployeeID] = pick{m.PeriodID, m.On}
		}
	}
	out := make([]assessorMark, 0, len(marks))
	for _, m := range marks {
		if last[m.EmployeeID].period == m.PeriodID {
			out = append(out, m)
		}
	}
	return out
}

// rankPeople orders people by the mean of all their assessor marks, lowest
// first. Expects marks that went through latestOnly.
func rankPeople(marks []assessorMark) []rankedPerson {
	type acc struct {
		period uuid.UUID
		sum    float64
		n      int
	}
	by := map[uuid.UUID]*acc{}
	for _, m := range marks {
		a := by[m.EmployeeID]
		if a == nil {
			a = &acc{period: m.PeriodID}
			by[m.EmployeeID] = a
		}
		a.sum += m.Score
		a.n++
	}
	out := make([]rankedPerson, 0, len(by))
	for id, a := range by {
		out = append(out, rankedPerson{UserID: id, PeriodID: a.period, Avg: a.sum / float64(a.n)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Avg != out[j].Avg {
			return out[i].Avg < out[j].Avg
		}
		return out[i].UserID.String() < out[j].UserID.String()
	})
	return out
}

// cutGroups splits the ranking into consecutive groups; the last may be short.
func cutGroups(list []rankedPerson, size int) [][]rankedPerson {
	if size < 1 {
		size = defaultGroupSize
	}
	var out [][]rankedPerson
	for start := 0; start < len(list); start += size {
		end := min(start+size, len(list))
		out = append(out, list[start:end])
	}
	return out
}

// groupStats is what the given people scored per competency, weakest first.
func groupStats(marks []assessorMark, members map[uuid.UUID]bool) []competencyStat {
	type acc struct {
		sum, min, max float64
		n             int
	}
	by := map[uuid.UUID]*acc{}
	for _, m := range marks {
		if !members[m.EmployeeID] {
			continue
		}
		a := by[m.CompetencyID]
		if a == nil {
			a = &acc{min: m.Score, max: m.Score}
			by[m.CompetencyID] = a
		}
		a.sum += m.Score
		a.n++
		a.min = math.Min(a.min, m.Score)
		a.max = math.Max(a.max, m.Score)
	}
	out := make([]competencyStat, 0, len(by))
	for id, a := range by {
		out = append(out, competencyStat{CompetencyID: id, Avg: a.sum / float64(a.n), Min: a.min, Max: a.max})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Avg != out[j].Avg {
			return out[i].Avg < out[j].Avg
		}
		return out[i].CompetencyID.String() < out[j].CompetencyID.String()
	})
	return out
}

// strengthAndZones reads the strong side (highest mean) and the development
// zones (up to three lowest) off groupStats. The strong side is never also a
// zone, however few criteria the campaigns have.
func strengthAndZones(stats []competencyStat) (*competencyStat, []competencyStat) {
	if len(stats) == 0 {
		return nil, nil
	}
	strength := stats[len(stats)-1]
	return &strength, stats[:min(maxDevZones, len(stats)-1)]
}

// sameScore compares a stored numeric(4,2) with a freshly computed mean.
func sameScore(stored, now float64) bool { return math.Abs(stored-now) < 0.0051 }

// groupsStale reports whether forming the set again would start from other
// numbers than the stored groups did: a mark, an assessee or a campaign's
// list changed since. Manual moves do not count, they are not a change in data.
func groupsStale(groups []LearningGroup, marks []assessorMark) bool {
	now := map[uuid.UUID]float64{}
	for _, p := range rankPeople(marks) {
		now[p.UserID] = p.Avg
	}
	stored := 0
	for _, g := range groups {
		members := map[uuid.UUID]bool{}
		for _, m := range g.Members {
			avg, ok := now[m.UserID]
			if !ok || !sameScore(m.AvgScore, avg) {
				return true
			}
			members[m.UserID] = true
			stored++
		}
		fresh := map[uuid.UUID]competencyStat{}
		for _, s := range groupStats(marks, members) {
			fresh[s.CompetencyID] = s
		}
		if len(fresh) != len(g.Competencies) {
			return true
		}
		for _, c := range g.Competencies {
			s, ok := fresh[c.CompetencyID]
			if !ok || !sameScore(c.AvgScore, s.Avg) || !sameScore(c.MinScore, s.Min) || !sameScore(c.MaxScore, s.Max) {
				return true
			}
		}
	}
	return stored != len(now)
}
