package competency

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"hrprogress/internal/auth"
	"hrprogress/internal/httpx"
)

// GET /me/assessment-periods/{period_id}/worklist — whom the caller scores in
// this campaign, per role, and on which criteria.
func (h *Handler) myWorklist(w http.ResponseWriter, r *http.Request) {
	periodID, err := uuid.Parse(chi.URLParam(r, "period_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_PARAM", "invalid period_id")
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	view, err := h.svc.Worklist(r.Context(), periodID, p.UserID, p.HasRole("HR_ADMIN"))
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "period not found")
	case errors.Is(err, ErrNotParticipant):
		httpx.WriteError(w, http.StatusForbidden, "NOT_PARTICIPANT", "вы не участвуете в оценке этой кампании")
	case err != nil:
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
	default:
		httpx.WriteJSON(w, http.StatusOK, view)
	}
}

// GET /me/assessment-todo
func (h *Handler) myTodo(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	todo, err := h.svc.MyTodo(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, todo)
}

// GET /assessment-periods/{period_id}/results (HR_ADMIN, ATS)
func (h *Handler) periodResults(w http.ResponseWriter, r *http.Request) {
	periodID, err := uuid.Parse(chi.URLParam(r, "period_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_PARAM", "invalid period_id")
		return
	}
	view, err := h.svc.repo.PeriodResults(r.Context(), periodID)
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "period not found")
	case err != nil:
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
	default:
		httpx.WriteJSON(w, http.StatusOK, view)
	}
}

// POST /assessment-periods/{period_id}/recompute (HR_ADMIN)
func (h *Handler) recomputePeriod(w http.ResponseWriter, r *http.Request) {
	periodID, err := uuid.Parse(chi.URLParam(r, "period_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_PARAM", "invalid period_id")
		return
	}
	n, err := h.svc.repo.RecomputePeriod(r.Context(), periodID)
	if err != nil {
		if _, gerr := h.svc.repo.GetPeriod(r.Context(), periodID); gerr != nil {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "period not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"consolidated": n})
}

// GET /assessment-results/workers/{user_id} — the «Ассессмент» tab of a
// profile. The worker, HR, AtS, the head of ДЧР and the worker's own heads
// (department / section) may read it; only HR sees campaigns that are not
// published yet.
func (h *Handler) workerResults(w http.ResponseWriter, r *http.Request) {
	workerID, err := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_PARAM", "invalid user_id")
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	isAdmin := p.HasRole("HR_ADMIN")
	allowed := isAdmin || p.HasRole("ATS") || p.UserID == workerID
	if !allowed {
		dept, section, err := h.svc.repo.WorkerPlacement(r.Context(), workerID)
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "worker not found")
			return
		}
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		scope, err := h.svc.repo.ViewerScopeOf(r.Context(), p.UserID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		allowed = scope.IsDCR ||
			(dept != nil && scope.Depts[*dept]) ||
			(section != nil && scope.Sections[*section])
	}
	if !allowed {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "нет доступа к результатам этого сотрудника")
		return
	}
	out, err := h.svc.repo.WorkerResults(r.Context(), workerID, isAdmin)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// GET /departments/{dept_id}/marks — the department's people with their
// latest matrix mark per competency. HR may add ?include_unpublished=1 to see
// campaigns under review; a section head sees only their sections.
func (h *Handler) departmentMarks(w http.ResponseWriter, r *http.Request) {
	deptID, err := uuid.Parse(chi.URLParam(r, "dept_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_PARAM", "invalid dept_id")
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	isAdmin := p.HasRole("HR_ADMIN")
	var sections []uuid.UUID
	if !isAdmin && !p.HasRole("ATS") {
		scope, err := h.svc.repo.ViewerScopeOf(r.Context(), p.UserID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		if !scope.IsDCR && !scope.Depts[deptID] {
			sections, err = h.svc.repo.SectionsInDept(r.Context(), deptID, scope.Sections)
			if err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
				return
			}
			if len(sections) == 0 {
				httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "нет доступа к оценкам этого департамента")
				return
			}
		}
	}
	includeUnpublished := isAdmin && r.URL.Query().Get("include_unpublished") == "1"
	rows, err := h.svc.repo.DepartmentMarks(r.Context(), deptID, includeUnpublished, sections)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rows)
}
