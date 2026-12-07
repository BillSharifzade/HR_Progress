package competency

import (
	"math"
	"testing"

	"github.com/google/uuid"
)

func ptr(id uuid.UUID) *uuid.UUID { return &id }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestConsolidate_GroupIsOneVoice(t *testing.T) {
	x, y := uuid.New(), uuid.New()
	res := Consolidate(CellInput{
		RequiredAssessors: []uuid.UUID{x, y},
		Rows: []MarkRow{
			{Role: "ASSESSOR", UserID: ptr(x), Score: 6},
			{Role: "ASSESSOR", UserID: ptr(y), Score: 8},
			{Role: "HEAD", UserID: ptr(uuid.New()), Score: 9},
			{Role: "DEPT_HEAD", UserID: ptr(uuid.New()), Score: 8},
			{Role: "DCR_HEAD", UserID: ptr(uuid.New()), Score: 7},
		},
	})
	// The documented example: avg(7, 9, 8, 7) = 7.75.
	if !res.Final || !near(res.Mark, 7.75) {
		t.Fatalf("got final=%v mark=%v, want final 7.75", res.Final, res.Mark)
	}
	if !near(res.Voices[VoiceAssessor], 7) {
		t.Fatalf("assessor voice = %v, want 7", res.Voices[VoiceAssessor])
	}
}

// The bug that left most cells without a matrix mark: the gate used every
// assessor in the campaign, so an employee assigned {X,Y} also waited for the
// assessors of other employees. Now only the employee's own assessors gate it,
// and a mark from an unassigned assessor does not count.
func TestConsolidate_OnlyAssignedAssessorsGateAndCount(t *testing.T) {
	x, y, z := uuid.New(), uuid.New(), uuid.New()
	res := Consolidate(CellInput{
		RequiredAssessors: []uuid.UUID{x, y},
		Rows: []MarkRow{
			{Role: "ASSESSOR", UserID: ptr(x), Score: 4},
			{Role: "ASSESSOR", UserID: ptr(y), Score: 6},
			{Role: "ASSESSOR", UserID: ptr(z), Score: 10}, // not assigned
		},
	})
	if !res.Final || !near(res.Mark, 5) {
		t.Fatalf("got final=%v mark=%v, want final 5", res.Final, res.Mark)
	}
	if res.AssessorsScored != 2 || res.AssessorsRequired != 2 {
		t.Fatalf("scored %d/%d", res.AssessorsScored, res.AssessorsRequired)
	}
}

func TestConsolidate_NotFinalUntilEveryAssignedAssessorScored(t *testing.T) {
	x, y := uuid.New(), uuid.New()
	res := Consolidate(CellInput{
		RequiredAssessors: []uuid.UUID{x, y},
		Rows: []MarkRow{
			{Role: "ASSESSOR", UserID: ptr(x), Score: 7},
			{Role: "HEAD", UserID: ptr(uuid.New()), Score: 9},
		},
	})
	if res.Final {
		t.Fatal("cell must not be final with one of two assessors missing")
	}
	if !res.HasVoices || !near(res.Mark, 8) {
		t.Fatalf("provisional mark = %v, want 8", res.Mark)
	}
}

// HR recording an offline assessment: no assessors in the system, marks typed
// into the four columns. Any voice makes it final; the «Ассессор» column (HRA)
// is the assessor voice.
func TestConsolidate_OfflineEntryWithoutAssessors(t *testing.T) {
	admin := uuid.New()
	res := Consolidate(CellInput{
		Rows: []MarkRow{
			{Role: "HRA", UserID: ptr(admin), Score: 6},
			{Role: "HEAD", UserID: ptr(admin), Score: 8},
		},
	})
	if !res.Final || !near(res.Mark, 7) {
		t.Fatalf("got final=%v mark=%v, want final 7", res.Final, res.Mark)
	}
}

func TestConsolidate_IndividualAssessorMarksOutrankHRAEntry(t *testing.T) {
	x := uuid.New()
	res := Consolidate(CellInput{
		RequiredAssessors: []uuid.UUID{x},
		Rows: []MarkRow{
			{Role: "ASSESSOR", UserID: ptr(x), Score: 4},
			{Role: "HRA", UserID: ptr(uuid.New()), Score: 10},
		},
	})
	if !near(res.Voices[VoiceAssessor], 4) {
		t.Fatalf("assessor voice = %v, want the assessor's own 4", res.Voices[VoiceAssessor])
	}
}

func TestConsolidate_TwoHeadsInOneRoleAreOneVoice(t *testing.T) {
	res := Consolidate(CellInput{
		Rows: []MarkRow{
			{Role: "HEAD", UserID: ptr(uuid.New()), Score: 4},
			{Role: "HEAD", UserID: ptr(uuid.New()), Score: 8},
			{Role: "DEPT_HEAD", UserID: ptr(uuid.New()), Score: 9},
		},
	})
	// HEAD voice 6, DEPT_HEAD 9 → 7.5 (not avg(4,8,9) = 7).
	if !near(res.Mark, 7.5) {
		t.Fatalf("mark = %v, want 7.5", res.Mark)
	}
}

func TestConsolidate_Divergence(t *testing.T) {
	res := Consolidate(CellInput{Rows: []MarkRow{
		{Role: "HRA", Score: 3}, {Role: "HEAD", Score: 8},
	}})
	if !res.Divergent {
		t.Fatal("3 vs 8 differ by 5 — must be divergent")
	}
	res = Consolidate(CellInput{Rows: []MarkRow{
		{Role: "HRA", Score: 4}, {Role: "HEAD", Score: 8},
	}})
	if res.Divergent {
		t.Fatal("a difference of exactly 4 is not divergent")
	}
}

func TestConsolidate_Empty(t *testing.T) {
	res := Consolidate(CellInput{RequiredAssessors: []uuid.UUID{uuid.New()}})
	if res.Final || res.HasVoices {
		t.Fatal("no marks: neither final nor voiced")
	}
	if res := Consolidate(CellInput{}); res.Final {
		t.Fatal("no marks and no assessors must not be final")
	}
}

func TestRoundMark(t *testing.T) {
	for in, want := range map[float64]int{0: 0, 5.5: 5, 5.6: 6, 7.49: 7, 9.99: 10, 10: 10} {
		if got := RoundMark(in); got != want {
			t.Errorf("RoundMark(%v) = %d, want %d", in, got, want)
		}
	}
}
