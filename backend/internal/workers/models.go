package workers

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Worker struct {
	ID              uuid.UUID  `json:"id"`
	Username        string     `json:"username"`
	EmployeeNo      int64      `json:"employee_no"`
	PersonnelNumber *string    `json:"personnel_number,omitempty"`
	OneFUserID      *int64     `json:"one_f_user_id,omitempty"`
	OneFIsManager   bool       `json:"one_f_is_manager"`
	PhoneNumber     *string    `json:"phone_number,omitempty"`
	LastSyncedAt    *time.Time `json:"last_synced_at,omitempty"`
	FullName        string     `json:"full_name"`
	Email           *string    `json:"email,omitempty"`
	BirthDate       *time.Time `json:"birth_date,omitempty"`
	DepartmentID    *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName  *string    `json:"department_name,omitempty"`
	SectionID       *uuid.UUID `json:"section_id,omitempty"`
	SectionName     *string    `json:"section_name,omitempty"`
	GradeID         *uuid.UUID `json:"grade_id,omitempty"`
	GradeName       *string    `json:"grade_name,omitempty"`
	GradeLevel      *int       `json:"grade_level,omitempty"`
	PositionID      *uuid.UUID `json:"position_id,omitempty"`
	PositionName    *string    `json:"position_name,omitempty"`
	Position        *string    `json:"position,omitempty"`
	Specialization  *string    `json:"specialization,omitempty"`
	TelegramID      *int64     `json:"telegram_id,omitempty"`
	HiredAt         *time.Time `json:"hired_at,omitempty"`
	Hobbies         *string    `json:"hobbies,omitempty"`
	IsActive        bool       `json:"is_active"`
	// DeactivationSource is 'manual' (HR switched the card off) or 'onef'
	// (the person is no longer in the 1F feed); nil while active.
	DeactivatedAt      *time.Time `json:"deactivated_at,omitempty"`
	DeactivationSource *string    `json:"deactivation_source,omitempty"`
	// FR-TP11: stamped when a campaign the worker took part in is published.
	LastAssessmentAt     *time.Time `json:"last_assessment_at,omitempty"`
	LastAssessmentStatus *string    `json:"last_assessment_status,omitempty"`
	// FR-TP10: heads derived from the org structure (SECTION_HEAD of the
	// worker's section, DEPT_HEAD of the department), comma-joined.
	SectionHeadNames *string  `json:"section_head_names,omitempty"`
	DeptHeadNames    *string  `json:"dept_head_names,omitempty"`
	Roles            []string `json:"roles"`
}

type WorkerSummary struct {
	ID              uuid.UUID  `json:"id"`
	EmployeeNo      int64      `json:"employee_no"`
	PersonnelNumber *string    `json:"personnel_number,omitempty"`
	OneFUserID      *int64     `json:"one_f_user_id,omitempty"`
	FullName        string     `json:"full_name"`
	DepartmentName  *string    `json:"department_name,omitempty"`
	SectionName     *string    `json:"section_name,omitempty"`
	GradeName       *string    `json:"grade_name,omitempty"`
	GradeLevel      *int       `json:"grade_level,omitempty"`
	PositionName    *string    `json:"position_name,omitempty"`
	HiredAt         *time.Time `json:"hired_at,omitempty"`
	IsActive        bool       `json:"is_active"`
}

type History struct {
	ID          uuid.UUID       `json:"id"`
	UserID      uuid.UUID       `json:"user_id"`
	EventKind   string          `json:"event_kind"`
	EventDate   time.Time       `json:"event_date"`
	Title       string          `json:"title"`
	Description *string         `json:"description,omitempty"`
	Meta        json.RawMessage `json:"meta,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	// Source: 'manual' (entered on the history tab), 'card' / 'onef' (written
	// by the movement trigger when the card or the 1F sync changed the
	// placement), 'cps' (imported from the ЦПС file).
	Source string `json:"source"`
}

// HistoryMeta is the placement a movement entry describes: where the person sat
// after the event. It is stored in `user_history.meta` as jsonb rather than as
// columns because it is a SNAPSHOT, not a live reference — a department may
// later be renamed, merged or dissolved, and the entry must keep reading the
// way it did on the day it was recorded.
//
// Both an id and a name are kept for each catalogue field. The id lets the
// entry be traced back to today's org tree when the unit still exists; the name
// is what the UI renders, and survives on its own when it does not. Company and
// position are names only — neither is a catalogue in this system.
type HistoryMeta struct {
	CompanyName    *string    `json:"company_name,omitempty"    validate:"omitempty,max=200"`
	DepartmentID   *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName *string    `json:"department_name,omitempty" validate:"omitempty,max=200"`
	SectionID      *uuid.UUID `json:"section_id,omitempty"`
	SectionName    *string    `json:"section_name,omitempty"    validate:"omitempty,max=200"`
	GradeID        *uuid.UUID `json:"grade_id,omitempty"`
	GradeName      *string    `json:"grade_name,omitempty"      validate:"omitempty,max=200"`
	PositionName   *string    `json:"position_name,omitempty"   validate:"omitempty,max=200"`
	// DatePrecision: the ЦПС knows some moves only to the year or month
	// ("year", "month"; absent = a day). Written by cmd/cpsimport and kept by
	// UpdateHistory while the date stays the same; not taken from the client.
	DatePrecision *string `json:"date_precision,omitempty"`
}

// FormatEventDate renders an entry's date as exactly as it is known.
func FormatEventDate(t time.Time, precision *string) string {
	switch {
	case precision != nil && *precision == "year":
		return t.Format("2006")
	case precision != nil && *precision == "month":
		return t.Format("01.2006")
	}
	return t.Format("02.01.2006")
}

// IsEmpty reports whether nothing at all was filled in, in which case the
// column is left NULL instead of holding an object of nulls.
func (m *HistoryMeta) IsEmpty() bool {
	return m == nil || (m.CompanyName == nil && m.DepartmentID == nil && m.DepartmentName == nil &&
		m.SectionID == nil && m.SectionName == nil && m.GradeID == nil &&
		m.GradeName == nil && m.PositionName == nil)
}

// MetaFields decodes the stored snapshot. Anything unreadable — a hand-edited
// row, or a shape from before this struct existed — yields the zero value, so
// callers never have to handle an error for what is display data.
func (h History) MetaFields() HistoryMeta {
	var m HistoryMeta
	if len(h.Meta) == 0 {
		return m
	}
	if err := json.Unmarshal(h.Meta, &m); err != nil {
		return HistoryMeta{}
	}
	return m
}

// Certification carries a certificate either as a link (SourceURL) or as an
// uploaded document (FileName/FileSize/ContentType, with the on-disk path kept
// server-side). Exactly one of the two is set; both may be absent, since a
// certificate with neither a scan nor a link is still worth recording.
//
// FilePath is deliberately NOT serialised — it is an internal storage detail,
// and clients fetch the bytes through the download endpoint instead.
type Certification struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"user_id"`
	Title       string     `json:"title"`
	IssuedBy    *string    `json:"issued_by,omitempty"`
	IssuedAt    *time.Time `json:"issued_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	SourceURL   *string    `json:"source_url,omitempty"`
	FilePath    *string    `json:"-"`
	FileName    *string    `json:"file_name,omitempty"`
	FileSize    *int64     `json:"file_size,omitempty"`
	ContentType *string    `json:"content_type,omitempty"`
	HasFile     bool       `json:"has_file"`
	Source      string     `json:"source"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Position struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	IsActive bool      `json:"is_active"`
}

type ListFilter struct {
	DepartmentID    *uuid.UUID
	SectionID       *uuid.UUID
	GradeID         *uuid.UUID
	Search          string
	IncludeInactive bool
}

// UpsertHistoryRequest is the body of both POST and PATCH on a history entry —
// an edit rewrites the whole record, so there is nothing for a second shape to
// express.
type UpsertHistoryRequest struct {
	EventKind   string       `json:"event_kind"   validate:"required,oneof=HIRED PROMOTED TRANSFERRED EXTERNAL_EXPERIENCE COMMENT OTHER"`
	EventDate   string       `json:"event_date"   validate:"required"`
	Title       string       `json:"title"        validate:"required,min=1,max=500"`
	Description *string      `json:"description"`
	Meta        *HistoryMeta `json:"meta"`
}

type UpsertCertificationRequest struct {
	Title     string  `json:"title"      validate:"required,min=1,max=300"`
	IssuedBy  *string `json:"issued_by"`
	IssuedAt  *string `json:"issued_at"`
	ExpiresAt *string `json:"expires_at"`
	SourceURL *string `json:"source_url" validate:"omitempty,url"`
}

type CreatePositionRequest struct {
	Name string `json:"name" validate:"required,min=1,max=200"`
}

type Section struct {
	ID           uuid.UUID `json:"id"`
	DepartmentID uuid.UUID `json:"department_id"`
	Code         *string   `json:"code,omitempty"`
	Name         string    `json:"name"`
	Description  *string   `json:"description,omitempty"`
	IsActive     bool      `json:"is_active"`
}

type CreateSectionRequest struct {
	DepartmentID uuid.UUID
	Code         *string
	Name         string
	Description  *string
}

type UpdateSectionRequest struct {
	Name        string
	Description *string
	IsActive    bool
}

type CreateWorkerRequest struct {
	Username        string     `json:"username"         validate:"omitempty,min=2,max=100"`
	FullName        string     `json:"full_name"        validate:"required,min=1,max=255"`
	Email           *string    `json:"email"`
	PersonnelNumber *string    `json:"personnel_number"`
	BirthDate       *string    `json:"birth_date"`
	DepartmentID    *uuid.UUID `json:"department_id"`
	SectionID       *uuid.UUID `json:"section_id"`
	GradeID         *uuid.UUID `json:"grade_id"`
	Position        *string    `json:"position"`
	Specialization  *string    `json:"specialization"`
	TelegramID      *int64     `json:"telegram_id"`
	HiredAt         *string    `json:"hired_at"`
	Hobbies         *string    `json:"hobbies"`
}

type RoleAssignment struct {
	ID                uuid.UUID  `json:"id"`
	UserID            uuid.UUID  `json:"user_id"`
	Role              string     `json:"role"`
	ScopeDepartmentID *uuid.UUID `json:"scope_department_id,omitempty"`
	ScopeDepartment   *string    `json:"scope_department,omitempty"`
	ScopeSectionID    *uuid.UUID `json:"scope_section_id,omitempty"`
	ScopeSection      *string    `json:"scope_section,omitempty"`
	GrantedByID       *uuid.UUID `json:"granted_by_id,omitempty"`
	GrantedByName     *string    `json:"granted_by_name,omitempty"`
	GrantedAt         time.Time  `json:"granted_at"`
}

type GrantRoleRequest struct {
	Role              string     `json:"role"                validate:"required,oneof=HR_ADMIN DEPT_HEAD SECTION_HEAD ASSESSOR PRECEPTOR ATS BOOK_SPACE"`
	ScopeDepartmentID *uuid.UUID `json:"scope_department_id"`
	ScopeSectionID    *uuid.UUID `json:"scope_section_id"`
}

type UpdateWorkerRequest struct {
	FullName        string     `json:"full_name"        validate:"required,min=1,max=255"`
	Email           *string    `json:"email"`
	PersonnelNumber *string    `json:"personnel_number"`
	BirthDate       *string    `json:"birth_date"`
	DepartmentID    *uuid.UUID `json:"department_id"`
	SectionID       *uuid.UUID `json:"section_id"`
	GradeID         *uuid.UUID `json:"grade_id"`
	Position        *string    `json:"position"`
	Specialization  *string    `json:"specialization"`
	TelegramID      *int64     `json:"telegram_id"`
	HiredAt         *string    `json:"hired_at"`
	Hobbies         *string    `json:"hobbies"`
}
