package workers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hrprogress/internal/auth"
	"hrprogress/internal/httpx"
)

// CPSProfile is the part of the approved ЦПС that the platform has nowhere
// else to keep: ДЧР's assessment of the person's strengths and areas to
// develop, their artifacts and development notes. It is written only by
// cmd/cpsimport — the approved file is the master copy, so there is no edit
// endpoint.
type CPSProfile struct {
	UserID           uuid.UUID `json:"user_id"`
	Strengths        *string   `json:"strengths"`
	Weaknesses       *string   `json:"weaknesses"`
	Artifacts        *string   `json:"artifacts"`
	DevelopmentNotes *string   `json:"development_notes"`
	ApprovedOn       string    `json:"approved_on"` // YYYY-MM-DD
	SourceFile       string    `json:"source_file"`
	ImportedAt       time.Time `json:"imported_at"`
}

func (r *Repository) GetCPSProfile(ctx context.Context, userID uuid.UUID) (*CPSProfile, error) {
	var p CPSProfile
	var approved time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT user_id, strengths, weaknesses, artifacts, development_notes,
		       approved_on, source_file, imported_at
		  FROM user_cps_profile WHERE user_id = $1`, userID).Scan(
		&p.UserID, &p.Strengths, &p.Weaknesses, &p.Artifacts, &p.DevelopmentNotes,
		&approved, &p.SourceFile, &p.ImportedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ApprovedOn = approved.Format("2006-01-02")
	return &p, nil
}

// CanSeeCPS: the approved ЦПС carries ДЧР's view of a person's weaknesses,
// so unlike the rest of the card it is not open to every colleague — nor to
// the person themselves until ДЧР decides otherwise. It is open to HR
// (HR_ADMIN, ATS), to the head of ДЧР, and to the person's own leadership:
// the head of their department or section.
func (r *Repository) CanSeeCPS(ctx context.Context, p auth.Principal, workerID uuid.UUID) (bool, error) {
	if p.HasRole("HR_ADMIN") || p.HasRole("ATS") {
		return true, nil
	}
	var ok bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM user_roles ur
		    JOIN departments d ON d.id = ur.scope_department_id AND d.deleted_at IS NULL
		   WHERE ur.user_id = $1 AND ur.role = 'DEPT_HEAD' AND d.code = 'ДЧР'
		  UNION ALL
		  SELECT 1 FROM user_roles ur JOIN users u ON u.id = $2
		   WHERE ur.user_id = $1 AND ur.user_id <> u.id AND (
		         (ur.role = 'DEPT_HEAD'    AND ur.scope_department_id = u.department_id) OR
		         (ur.role = 'SECTION_HEAD' AND ur.scope_section_id    = u.section_id)))`,
		p.UserID, workerID).Scan(&ok)
	return ok, err
}

func (h *Handler) getCPS(w http.ResponseWriter, r *http.Request) {
	id, err := workerID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "worker_id")
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	allowed, err := h.repo.CanSeeCPS(r.Context(), p, id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if !allowed {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "ЦПС is visible to HR and the employee's leadership")
		return
	}
	cps, err := h.repo.GetCPSProfile(r.Context(), id)
	writeResult(w, http.StatusOK, cps, err)
}
