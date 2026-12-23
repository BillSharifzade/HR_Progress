package competency

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Kind string

const (
	KindLK Kind = "LK"
	KindUK Kind = "UK"
	KindPK Kind = "PK"
)

type Competency struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Kind         Kind      `json:"kind"`
	Name         string    `json:"name"`
	Description  *string   `json:"description,omitempty"`
	WhyImportant *string   `json:"why_important,omitempty"`
	SortOrder    int       `json:"sort_order"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Requirement struct {
	ID             uuid.UUID `json:"id"`
	DepartmentID   uuid.UUID `json:"department_id"`
	CompetencyID   uuid.UUID `json:"competency_id"`
	CompetencyCode string    `json:"competency_code,omitempty"`
	CompetencyName string    `json:"competency_name,omitempty"`
	CompetencyKind Kind      `json:"competency_kind,omitempty"`
	GradeID        uuid.UUID `json:"grade_id"`
	GradeLevel     int       `json:"grade_level,omitempty"`
	GradeName      string    `json:"grade_name,omitempty"`
	RequiredMin    *int      `json:"required_min"`
	IsKey          bool      `json:"is_key"`
	Description    *string   `json:"description,omitempty"`
}

type UpsertRequirementRequest struct {
	CompetencyID uuid.UUID `json:"competency_id" validate:"required"`
	GradeID      uuid.UUID `json:"grade_id"      validate:"required"`
	RequiredMin  *int      `json:"required_min"`
	IsKey        bool      `json:"is_key"`
	Description  *string   `json:"description"`
}

type Period struct {
	ID            uuid.UUID   `json:"id"`
	Title         string      `json:"title"`
	DepartmentID  *uuid.UUID  `json:"department_id,omitempty"`
	PeriodStart   time.Time   `json:"period_start"`
	PeriodEnd     time.Time   `json:"period_end"`
	IsActive      bool        `json:"is_active"`
	Status        string      `json:"status"`
	GroupSize     int         `json:"group_size"`
	ConfirmedAt   *time.Time  `json:"confirmed_at,omitempty"`
	PublishedAt   *time.Time  `json:"published_at,omitempty"`
	CreatedBy     *uuid.UUID  `json:"created_by,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	DepartmentIDs []uuid.UUID `json:"department_ids,omitempty"`
	SectionIDs    []uuid.UUID `json:"section_ids,omitempty"`
}

type CreatePeriodRequest struct {
	Title         string           `json:"title"        validate:"required,min=1,max=200"`
	DepartmentID  *string          `json:"department_id"`
	PeriodStart   string           `json:"period_start" validate:"required"`
	PeriodEnd     string           `json:"period_end"   validate:"required"`
	GroupSize     *int             `json:"group_size"   validate:"omitempty,min=1"`
	DepartmentIDs []string         `json:"department_ids"`
	SectionIDs    []string         `json:"section_ids"`
	Criteria      []CriterionInput `json:"criteria"`
}

// UpdatePeriodRequest edits a campaign's own attributes and targeting. Status,
// confirmed_at and published_at are owned by the lifecycle transitions and are
// not editable here.
type UpdatePeriodRequest struct {
	Title         string   `json:"title"        validate:"required,min=1,max=200"`
	DepartmentID  *string  `json:"department_id"`
	PeriodStart   string   `json:"period_start" validate:"required"`
	PeriodEnd     string   `json:"period_end"   validate:"required"`
	GroupSize     *int     `json:"group_size"   validate:"omitempty,min=1"`
	IsActive      *bool    `json:"is_active"`
	DepartmentIDs []string `json:"department_ids"`
	SectionIDs    []string `json:"section_ids"`
}

// ── Criteria (FR-AS3) ────────────────────────────────────────────────────────

// Criterion is a competency selected for a campaign with a passing score.
type Criterion struct {
	ID             uuid.UUID `json:"id"`
	PeriodID       uuid.UUID `json:"period_id"`
	CompetencyID   uuid.UUID `json:"competency_id"`
	CompetencyCode string    `json:"competency_code,omitempty"`
	Name           string    `json:"name"`
	Description    *string   `json:"description,omitempty"`
	MinScore       *int      `json:"min_score,omitempty"`
	SortOrder      int       `json:"sort_order"`
}

type CriterionInput struct {
	CompetencyID uuid.UUID `json:"competency_id" validate:"required"`
	Name         *string   `json:"name"`
	Description  *string   `json:"description"`
	MinScore     *int      `json:"min_score" validate:"omitempty,min=1,max=10"`
}

type SetCriteriaRequest struct {
	Criteria []CriterionInput `json:"criteria" validate:"required,min=1,dive"`
}

// ── Assessees (FR-AS2) ───────────────────────────────────────────────────────

// Assessee is an employee being evaluated in a campaign.
type Assessee struct {
	ID           uuid.UUID  `json:"id"`
	PeriodID     uuid.UUID  `json:"period_id"`
	UserID       uuid.UUID  `json:"user_id"`
	FullName     string     `json:"full_name,omitempty"`
	Status       string     `json:"status"`
	GradeID      *uuid.UUID `json:"grade_id,omitempty"`
	GradeName    *string    `json:"grade_name,omitempty"`
	DepartmentID *uuid.UUID `json:"department_id,omitempty"`
	AddedAt      time.Time  `json:"added_at"`
}

// AddAssesseesRequest assigns assessees by department, section, and/or individuals.
type AddAssesseesRequest struct {
	UserIDs       []string `json:"user_ids"`
	DepartmentIDs []string `json:"department_ids"`
	SectionIDs    []string `json:"section_ids"`
}

// ── Per-assessee assessors (FR-AS4) ──────────────────────────────────────────

type AssesseeAssessor struct {
	ID             uuid.UUID `json:"id"`
	PeriodID       uuid.UUID `json:"period_id"`
	AssesseeUserID uuid.UUID `json:"assessee_user_id"`
	AssessorUserID uuid.UUID `json:"assessor_user_id"`
	AssessorName   string    `json:"assessor_name,omitempty"`
}

type SetAssessorsRequest struct {
	AssessorUserIDs []string `json:"assessor_user_ids" validate:"required"`
}

// ── Interpretation reference / справочник (FR-AS7.2) ─────────────────────────

type Interpretation struct {
	ID             uuid.UUID  `json:"id"`
	DepartmentID   uuid.UUID  `json:"department_id"`
	DepartmentName string     `json:"department_name,omitempty"`
	GradeID        uuid.UUID  `json:"grade_id"`
	GradeName      string     `json:"grade_name,omitempty"`
	CompetencyID   uuid.UUID  `json:"competency_id"`
	CompetencyName string     `json:"competency_name,omitempty"`
	Score          int        `json:"score"`
	Text           string     `json:"text"`
	Version        int        `json:"version"`
	IsActive       bool       `json:"is_active"`
	CreatedBy      *uuid.UUID `json:"created_by,omitempty"`
	UpdatedBy      *uuid.UUID `json:"updated_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type UpsertInterpretationRequest struct {
	DepartmentID uuid.UUID `json:"department_id" validate:"required"`
	GradeID      uuid.UUID `json:"grade_id"      validate:"required"`
	CompetencyID uuid.UUID `json:"competency_id" validate:"required"`
	// No `required`: it rejects the zero value, and 0 is a valid score.
	Score int    `json:"score" validate:"min=0,max=10"`
	Text  string `json:"text"  validate:"required,min=1"`
}

// CopyInterpretationsRequest copies all active interpretations from one
// (department, grade) to another (FR-AS7.2.4).
type CopyInterpretationsRequest struct {
	FromDepartmentID uuid.UUID  `json:"from_department_id" validate:"required"`
	ToDepartmentID   uuid.UUID  `json:"to_department_id"   validate:"required"`
	FromGradeID      *uuid.UUID `json:"from_grade_id"`
	ToGradeID        *uuid.UUID `json:"to_grade_id"`
	Overwrite        bool       `json:"overwrite"`
}

type InterpretationHistoryEntry struct {
	ID               uuid.UUID  `json:"id"`
	InterpretationID *uuid.UUID `json:"interpretation_id,omitempty"`
	Score            int        `json:"score"`
	Text             string     `json:"text"`
	Version          int        `json:"version"`
	Action           string     `json:"action"`
	ChangedBy        *uuid.UUID `json:"changed_by,omitempty"`
	ChangedAt        time.Time  `json:"changed_at"`
}

// InterpretationLookup is the response for the auto-interpretation lookup.
type InterpretationLookup struct {
	Found bool   `json:"found"`
	Text  string `json:"text,omitempty"`
}

// ── Learning groups (FR-AS13) ────────────────────────────────────────────────

// GroupSetSummary is one row of the list of sets.
type GroupSetSummary struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	GroupSize   int        `json:"group_size"`
	FormedAt    time.Time  `json:"formed_at"`
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty"`
	Groups      int        `json:"groups"`
	People      int        `json:"people"`
	Campaigns   []string   `json:"campaigns"`
}

// GroupSet is a set of learning groups formed across campaigns.
type GroupSet struct {
	ID          uuid.UUID         `json:"id"`
	Title       string            `json:"title"`
	GroupSize   int               `json:"group_size"`
	FormedAt    time.Time         `json:"formed_at"`
	ConfirmedAt *time.Time        `json:"confirmed_at,omitempty"`
	Campaigns   []GroupCampaign   `json:"campaigns"`
	Groups      []LearningGroup   `json:"groups"`
	Ungrouped   []UngroupedPerson `json:"ungrouped"`
	// Stale: marks or assessees changed after the groups were formed.
	Stale bool `json:"stale"`
}

// GroupCampaign is a campaign as a source of groups.
type GroupCampaign struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	PeriodStart time.Time  `json:"period_start"`
	PeriodEnd   time.Time  `json:"period_end"`
	People      int        `json:"people"`
	Ranked      int        `json:"ranked"` // people with assessor marks
	Ready       bool       `json:"ready"`  // results confirmed
	SetID       *uuid.UUID `json:"set_id,omitempty"`
	SetTitle    *string    `json:"set_title,omitempty"`
}

type LearningGroup struct {
	ID                   uuid.UUID         `json:"id"`
	GroupNo              int               `json:"group_no"`
	ScoreMin             *float64          `json:"score_min,omitempty"`
	ScoreMax             *float64          `json:"score_max,omitempty"`
	StrengthCompetencyID *uuid.UUID        `json:"strength_competency_id,omitempty"`
	StrengthName         string            `json:"strength_name,omitempty"`
	StrengthScore        *float64          `json:"strength_score,omitempty"`
	Members              []GroupMember     `json:"members"`
	DevZones             []DevZone         `json:"dev_zones"`
	Competencies         []GroupCompetency `json:"competencies"` // weakest first
}

type GroupMember struct {
	ID             uuid.UUID `json:"id"`
	GroupID        uuid.UUID `json:"group_id"`
	UserID         uuid.UUID `json:"user_id"`
	FullName       string    `json:"full_name"`
	IsActive       bool      `json:"is_active"`
	DepartmentCode string    `json:"department_code,omitempty"`
	DepartmentName string    `json:"department_name,omitempty"`
	AvgScore       float64   `json:"avg_score"`
	Position       int       `json:"position"` // place in the set's ranking
}

type DevZone struct {
	CompetencyID   uuid.UUID `json:"competency_id"`
	CompetencyName string    `json:"competency_name,omitempty"`
	AvgScore       float64   `json:"avg_score"`
	Rank           int       `json:"rank"`
}

type GroupCompetency struct {
	CompetencyID   uuid.UUID `json:"competency_id"`
	CompetencyName string    `json:"competency_name"`
	AvgScore       float64   `json:"avg_score"`
	MinScore       float64   `json:"min_score"`
	MaxScore       float64   `json:"max_score"`
}

// UngroupedPerson was in a campaign of the set but has no assessor marks.
type UngroupedPerson struct {
	UserID         uuid.UUID `json:"user_id"`
	FullName       string    `json:"full_name"`
	IsActive       bool      `json:"is_active"`
	DepartmentCode string    `json:"department_code,omitempty"`
	DepartmentName string    `json:"department_name,omitempty"`
	CampaignTitle  string    `json:"campaign_title"`
}

type FormGroupSetRequest struct {
	Title     string      `json:"title"      validate:"required,max=200"`
	GroupSize int         `json:"group_size" validate:"omitempty,min=1,max=100"`
	PeriodIDs []uuid.UUID `json:"period_ids" validate:"required,min=1"`
}

type MoveMemberRequest struct {
	UserID    uuid.UUID `json:"user_id"        validate:"required"`
	ToGroupID uuid.UUID `json:"to_group_id"    validate:"required"`
}

type GroupJournalEntry struct {
	ID        uuid.UUID       `json:"id"`
	Action    string          `json:"action"`
	Detail    json.RawMessage `json:"detail,omitempty"`
	ActorName string          `json:"actor_name,omitempty"`
	At        time.Time       `json:"at"`
}

type Score struct {
	ID uuid.UUID `json:"id"`
	// UserID is whose mark this is (for HR entering an offline assessment, HR
	// itself); AssessorName is that person's name — set by ListScores only.
	UserID             *uuid.UUID `json:"user_id,omitempty"`
	AssessorName       *string    `json:"assessor_name,omitempty"`
	PeriodID           uuid.UUID  `json:"period_id"`
	EmployeeID         uuid.UUID  `json:"employee_id"`
	CompetencyID       uuid.UUID  `json:"competency_id"`
	AssessorRole       string     `json:"assessor_role"`
	Score              *float64   `json:"score"`
	Feedback           *string    `json:"feedback,omitempty"`
	AutoInterpretation *string    `json:"auto_interpretation,omitempty"`
	AssessedBy         *uuid.UUID `json:"assessed_by,omitempty"`
	AssessedAt         *time.Time `json:"assessed_at,omitempty"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type UpsertScoreRequest struct {
	EmployeeID   uuid.UUID `json:"employee_id"   validate:"required"`
	CompetencyID uuid.UUID `json:"competency_id" validate:"required"`
	AssessorRole string    `json:"assessor_role" validate:"omitempty,oneof=HEAD DEPT_HEAD HRA DCR_HEAD ASSESSOR"`
	// omitempty only skips a nil pointer here — a pointer to 0 still validates,
	// so the bound has to be min=0 for a 0 mark to get through.
	Score    *float64 `json:"score" validate:"omitempty,min=0,max=10"`
	Feedback *string  `json:"feedback"`
}

// Participant is one user assigned to score in a period.
type Participant struct {
	ID       uuid.UUID `json:"id"`
	PeriodID uuid.UUID `json:"period_id"`
	UserID   uuid.UUID `json:"user_id"`
	Role     string    `json:"role"`
	UserName string    `json:"user_name,omitempty"`
	FullName string    `json:"full_name,omitempty"`
	AddedAt  time.Time `json:"added_at"`
}

type ParticipantInput struct {
	UserID uuid.UUID `json:"user_id" validate:"required"`
	Role   string    `json:"role"    validate:"required,oneof=HEAD DEPT_HEAD HRA DCR_HEAD ASSESSOR"`
}

type AddParticipantsRequest struct {
	Participants []ParticipantInput `json:"participants" validate:"required,min=1,dive"`
}

// ConsolidatedScore is the finalized matrix mark for (period, worker,
// competency): the average of equally-weighted voices — the assessor group as
// one voice (their average) plus each HEAD / DEPT_HEAD / DCR_HEAD (see
// MaybeFinalize).
type ConsolidatedScore struct {
	ID           uuid.UUID `json:"id"`
	PeriodID     uuid.UUID `json:"period_id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	CompetencyID uuid.UUID `json:"competency_id"`
	AvgScore     float64   `json:"avg_score"`
	FinalizedAt  time.Time `json:"finalized_at"`
}

// MyPeriod is the listing of a period a user is participating in.
type MyPeriod struct {
	PeriodID     uuid.UUID  `json:"period_id"`
	Title        string     `json:"title"`
	PeriodStart  time.Time  `json:"period_start"`
	PeriodEnd    time.Time  `json:"period_end"`
	IsActive     bool       `json:"is_active"`
	Status       string     `json:"status"`
	Roles        []string   `json:"roles"`
	Department   *string    `json:"department,omitempty"`
	DepartmentID *uuid.UUID `json:"department_id,omitempty"`
}

type Department struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	IsActive    bool   `json:"is_active"`
}

// MatrixRow is a single competency row in the assessment matrix view.
type MatrixRow struct {
	Competency   Competency      `json:"competency"`
	Requirements map[string]int  `json:"requirements"` // grade_level → required_min
	KeyGrades    map[string]bool `json:"key_grades"`   // grade_level → is_key
	Scores       []Score         `json:"scores"`
}

type Employee struct {
	ID         uuid.UUID  `json:"id"`
	FullName   string     `json:"full_name"`
	GradeID    *uuid.UUID `json:"grade_id,omitempty"`
	GradeName  *string    `json:"grade_name,omitempty"`
	GradeLevel *int       `json:"grade_level,omitempty"`
	SectionID  *uuid.UUID `json:"section_id,omitempty"`
}

type Grade struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Level       int       `json:"level"`
	Description *string   `json:"description,omitempty"`
	IsActive    bool      `json:"is_active"`
}

type CreateDepartmentRequest struct {
	Name        string  `json:"name"        validate:"required,min=1,max=200"`
	Description *string `json:"description"`
}

type UpdateDepartmentRequest struct {
	Name        string  `json:"name"        validate:"required,min=1,max=200"`
	Description *string `json:"description"`
	IsActive    bool    `json:"is_active"`
}

type CreateCompetencyRequest struct {
	Kind         Kind    `json:"kind"          validate:"required,oneof=LK UK PK"`
	Name         string  `json:"name"          validate:"required,min=1,max=200"`
	Description  *string `json:"description"`
	WhyImportant *string `json:"why_important"`
}

type UpdateCompetencyRequest struct {
	Kind         Kind    `json:"kind"          validate:"required,oneof=LK UK PK"`
	Name         string  `json:"name"          validate:"required,min=1,max=200"`
	Description  *string `json:"description"`
	WhyImportant *string `json:"why_important"`
	IsActive     bool    `json:"is_active"`
}

type ReorderCompetenciesRequest struct {
	IDs []string `json:"ids" validate:"required,min=1"`
}

// ── Assessment flow views (flow.go) ─────────────────────────────────────────

// WorkEmployee is a person being assessed, as the scoring and results screens
// need them.
type WorkEmployee struct {
	ID             uuid.UUID  `json:"id"`
	FullName       string     `json:"full_name"`
	GradeID        *uuid.UUID `json:"grade_id,omitempty"`
	GradeName      *string    `json:"grade_name,omitempty"`
	GradeLevel     *int       `json:"grade_level,omitempty"`
	DepartmentID   *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName *string    `json:"department_name,omitempty"`
	SectionID      *uuid.UUID `json:"section_id,omitempty"`
}

// PeriodCompetency is one competency a campaign assesses.
type PeriodCompetency struct {
	CompetencyID uuid.UUID `json:"competency_id"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	Code         string    `json:"code"`
	MinScore     *int      `json:"min_score,omitempty"`
}

// RequirementLite is a matrix requirement for the «Мин.» column.
type RequirementLite struct {
	DepartmentID uuid.UUID `json:"department_id"`
	GradeLevel   int       `json:"grade_level"`
	CompetencyID uuid.UUID `json:"competency_id"`
	RequiredMin  *int      `json:"required_min"`
	IsKey        bool      `json:"is_key"`
}

// WorklistView: GET /me/assessment-periods/{id}/worklist.
type WorklistView struct {
	Period       Period                    `json:"period"`
	Roles        []string                  `json:"roles"`
	ByRole       map[string][]WorkEmployee `json:"by_role"`
	Competencies []PeriodCompetency        `json:"competencies"`
	Requirements []RequirementLite         `json:"requirements"`
	AcceptsMarks bool                      `json:"accepts_marks"`
}

// PeriodResultCell is one assessee × criterion of the campaign results.
type PeriodResultCell struct {
	CompetencyID      uuid.UUID          `json:"competency_id"`
	Mark              *float64           `json:"mark"`
	Final             bool               `json:"final"`
	Voices            map[string]float64 `json:"voices"`
	AssessorsScored   int                `json:"assessors_scored"`
	AssessorsRequired int                `json:"assessors_required"`
	Divergent         bool               `json:"divergent"`
	RequiredMin       *int               `json:"required_min"`
	IsKey             bool               `json:"is_key"`
}

type PeriodResultRow struct {
	Employee WorkEmployee       `json:"employee"`
	Cells    []PeriodResultCell `json:"cells"`
}

// PeriodResultsView: GET /assessment-periods/{id}/results.
type PeriodResultsView struct {
	Period       Period             `json:"period"`
	Competencies []PeriodCompetency `json:"competencies"`
	Rows         []PeriodResultRow  `json:"rows"`
	CellsTotal   int                `json:"cells_total"`
	CellsFinal   int                `json:"cells_final"`
}

// WorkerResult is one matrix mark of a worker: GET /assessment-results/workers/{id}.
type WorkerResult struct {
	PeriodID       uuid.UUID          `json:"period_id"`
	PeriodTitle    string             `json:"period_title"`
	Status         string             `json:"status"`
	PeriodStart    time.Time          `json:"period_start"`
	PeriodEnd      time.Time          `json:"period_end"`
	PublishedAt    *time.Time         `json:"published_at,omitempty"`
	CompetencyID   uuid.UUID          `json:"competency_id"`
	CompetencyName string             `json:"competency_name"`
	Kind           string             `json:"kind"`
	Mark           float64            `json:"mark"`
	Voices         map[string]float64 `json:"voices"`
	Divergent      bool               `json:"divergent"`
	RequiredMin    *int               `json:"required_min"`
	IsKey          bool               `json:"is_key"`
	// Gap = mark − required minimum for the worker's current department and
	// grade; negative is a development zone.
	Gap *float64 `json:"gap"`
}

// DeptMark is the latest matrix mark of one employee in one competency.
type DeptMark struct {
	Mark        float64   `json:"mark"`
	Divergent   bool      `json:"divergent"`
	PeriodID    uuid.UUID `json:"period_id"`
	PeriodTitle string    `json:"period_title"`
	Status      string    `json:"status"`
	PeriodEnd   time.Time `json:"period_end"`
}

// DeptMarksRow: GET /departments/{id}/marks.
type DeptMarksRow struct {
	EmployeeID  uuid.UUID           `json:"employee_id"`
	FullName    string              `json:"full_name"`
	GradeLevel  *int                `json:"grade_level,omitempty"`
	GradeName   *string             `json:"grade_name,omitempty"`
	SectionName *string             `json:"section_name,omitempty"`
	Marks       map[string]DeptMark `json:"marks"` // keyed by competency id
}

// TodoPeriod is the unscored work of one campaign.
type TodoPeriod struct {
	PeriodID         uuid.UUID `json:"period_id"`
	Title            string    `json:"title"`
	Status           string    `json:"status"`
	PeriodEnd        time.Time `json:"period_end"`
	PendingEmployees int       `json:"pending_employees"`
	PendingCells     int       `json:"pending_cells"`
	TotalCells       int       `json:"total_cells"`
}

// Todo: GET /me/assessment-todo.
type Todo struct {
	PendingCells   int          `json:"pending_cells"`
	PendingPeriods int          `json:"pending_periods"`
	Periods        []TodoPeriod `json:"periods"`
}
