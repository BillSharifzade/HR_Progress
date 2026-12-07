package competency

import (
	"math"

	"github.com/google/uuid"
)

// Evaluator roles that each count as one voice in the matrix mark.
var headRoles = []string{"HEAD", "DEPT_HEAD", "DCR_HEAD"}

// VoiceAssessor is the key of the assessor-group voice in CellResult.Voices.
// It is shown to users as «Ассессор»; on the wire it is the HRA slot, which is
// what the original МК spreadsheet called the assessor column.
const VoiceAssessor = "HRA"

// MarkRow is one saved, non-empty mark for a cell.
type MarkRow struct {
	Role   string
	UserID *uuid.UUID
	Score  float64
}

// CellInput is everything the matrix mark of one (period, employee,
// competency) cell depends on.
type CellInput struct {
	Rows []MarkRow
	// RequiredAssessors are the assessors who must all have scored before the
	// cell is final: the ones assigned to this employee, or — when none are
	// assigned individually — the campaign's assessor group. Empty for a
	// period with no assessors at all (HR recording an offline assessment).
	RequiredAssessors []uuid.UUID
}

// CellResult is the consolidated outcome of a cell.
type CellResult struct {
	// Mark is the average of the voices present; meaningful when HasVoices.
	Mark      float64
	HasVoices bool
	// Final: the cell counts as assessed and is written to
	// assessment_consolidated (the matrix mark).
	Final bool
	// Voices by role: HRA (the assessor group as ONE voice), HEAD, DEPT_HEAD,
	// DCR_HEAD.
	Voices            map[string]float64
	AssessorsScored   int
	AssessorsRequired int
	// Divergent: two voices differ by more than 4 points.
	Divergent bool
}

// Consolidate computes the matrix mark of one cell. The rule (agreed
// 2026-06-30, "Way A"):
//
//   - the assessor group is ONE voice: the average of the marks of the
//     assessors required for this employee. Marks from assessors who are not
//     assigned to this employee do not count. When there are no individual
//     assessor marks, a mark HR entered in the «Ассессор» column (role HRA)
//     stands in for the group;
//   - the head of the section, the head of the department and the head of ДЧР
//     are one voice each; two marks in the same role are averaged into that
//     role's one voice;
//   - the matrix mark is the plain average of the voices present.
//
// The cell is final once every required assessor has scored; heads fold in
// whenever their marks exist. With no required assessors (an offline
// assessment HR is recording) any voice makes it final.
func Consolidate(in CellInput) CellResult {
	res := CellResult{Voices: map[string]float64{}, AssessorsRequired: len(in.RequiredAssessors)}

	required := make(map[uuid.UUID]bool, len(in.RequiredAssessors))
	for _, id := range in.RequiredAssessors {
		required[id] = true
	}

	var assessorSum, hraSum float64
	var assessorN, hraN int
	scoredBy := map[uuid.UUID]bool{}
	roleSum := map[string]float64{}
	roleN := map[string]int{}

	for _, r := range in.Rows {
		switch r.Role {
		case "ASSESSOR":
			if len(required) > 0 && (r.UserID == nil || !required[*r.UserID]) {
				continue
			}
			assessorSum += r.Score
			assessorN++
			if r.UserID != nil {
				scoredBy[*r.UserID] = true
			}
		case "HRA":
			hraSum += r.Score
			hraN++
		case "HEAD", "DEPT_HEAD", "DCR_HEAD":
			roleSum[r.Role] += r.Score
			roleN[r.Role]++
		}
	}

	switch {
	case assessorN > 0:
		res.Voices[VoiceAssessor] = assessorSum / float64(assessorN)
	case hraN > 0:
		res.Voices[VoiceAssessor] = hraSum / float64(hraN)
	}
	for _, role := range headRoles {
		if roleN[role] > 0 {
			res.Voices[role] = roleSum[role] / float64(roleN[role])
		}
	}

	for id := range required {
		if scoredBy[id] {
			res.AssessorsScored++
		}
	}

	if len(res.Voices) > 0 {
		var sum float64
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, v := range res.Voices {
			sum += v
			lo = math.Min(lo, v)
			hi = math.Max(hi, v)
		}
		res.HasVoices = true
		res.Mark = sum / float64(len(res.Voices))
		res.Divergent = hi-lo > 4
	}

	if len(required) > 0 {
		res.Final = res.AssessorsScored == len(required)
	} else {
		res.Final = res.HasVoices
	}
	return res
}

// RoundMark rounds a fractional mark to the integer used to pick an
// interpretation text. Half rounds DOWN (5.5 → 5, 5.6 → 6) — the same product
// rule as roundMark in frontend/src/utils/mark.ts, so the text stored with a
// mark is the one the screen showed.
func RoundMark(x float64) int {
	f := math.Floor(x)
	if x-f > 0.5 {
		return int(f) + 1
	}
	return int(f)
}
