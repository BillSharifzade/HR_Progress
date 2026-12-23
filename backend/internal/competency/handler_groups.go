package competency

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"hrprogress/internal/auth"
	"hrprogress/internal/httpx"
)

// mountGroupSets: learning groups formed across campaigns (FR-AS13). Admin and
// AtS read them; only the admin forms, moves and confirms.
func (h *Handler) mountGroupSets(r chi.Router, jwt *auth.JWTIssuer) {
	r.Route("/learning-group-sets", func(r chi.Router) {
		r.Use(auth.RequireAuth(jwt))
		r.With(requireAdminOrATS).Get("/", h.listGroupSets)
		r.With(requireAdmin).Post("/", h.formGroupSet)
		r.With(requireAdmin).Get("/campaigns", h.listGroupCampaigns)
		r.Route("/{set_id}", func(r chi.Router) {
			r.With(requireAdminOrATS).Get("/", h.getGroupSet)
			r.With(requireAdminOrATS).Get("/journal", h.listGroupSetJournal)
			r.With(requireAdmin).Post("/form", h.formGroupSet)
			r.With(requireAdmin).Post("/move", h.moveGroupMember)
			r.With(requireAdmin).Post("/confirm", h.confirmGroupSet)
			r.With(requireAdmin).Delete("/", h.deleteGroupSet)
		})
	})
}

func groupSetID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "set_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_PARAM", "invalid set_id")
		return uuid.Nil, false
	}
	return id, true
}

func writeGroupSetError(w http.ResponseWriter, err error) {
	var refusal *GroupSetError
	switch {
	case errors.As(err, &refusal):
		httpx.WriteError(w, http.StatusConflict, refusal.Code, refusal.Message)
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Набор групп не найден")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
	}
}

func writeGroupSet(w http.ResponseWriter, status int, out any, err error) {
	if err != nil {
		writeGroupSetError(w, err)
		return
	}
	httpx.WriteJSON(w, status, out)
}

func (h *Handler) listGroupSets(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListGroupSets(r.Context())
	writeGroupSet(w, http.StatusOK, out, err)
}

func (h *Handler) listGroupCampaigns(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListGroupCampaigns(r.Context())
	writeGroupSet(w, http.StatusOK, out, err)
}

func (h *Handler) getGroupSet(w http.ResponseWriter, r *http.Request) {
	id, ok := groupSetID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetGroupSet(r.Context(), id)
	writeGroupSet(w, http.StatusOK, out, err)
}

func (h *Handler) listGroupSetJournal(w http.ResponseWriter, r *http.Request) {
	id, ok := groupSetID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ListGroupSetJournal(r.Context(), id)
	writeGroupSet(w, http.StatusOK, out, err)
}

// formGroupSet serves both creating a set and forming one again.
func (h *Handler) formGroupSet(w http.ResponseWriter, r *http.Request) {
	var id *uuid.UUID
	status := http.StatusCreated
	if chi.URLParam(r, "set_id") != "" {
		v, ok := groupSetID(w, r)
		if !ok {
			return
		}
		id, status = &v, http.StatusOK
	}
	var req FormGroupSetRequest
	if !h.decodeValid(w, r, &req) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.FormGroupSet(r.Context(), id, req, p.UserID)
	writeGroupSet(w, status, out, err)
}

func (h *Handler) moveGroupMember(w http.ResponseWriter, r *http.Request) {
	id, ok := groupSetID(w, r)
	if !ok {
		return
	}
	var req MoveMemberRequest
	if !h.decodeValid(w, r, &req) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.MoveGroupMember(r.Context(), id, req, p.UserID)
	writeGroupSet(w, http.StatusOK, out, err)
}

func (h *Handler) confirmGroupSet(w http.ResponseWriter, r *http.Request) {
	id, ok := groupSetID(w, r)
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.ConfirmGroupSet(r.Context(), id, p.UserID)
	writeGroupSet(w, http.StatusOK, out, err)
}

func (h *Handler) deleteGroupSet(w http.ResponseWriter, r *http.Request) {
	id, ok := groupSetID(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteGroupSet(r.Context(), id); err != nil {
		writeGroupSetError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) decodeValid(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_JSON", "invalid JSON")
		return false
	}
	if err := h.validate.Struct(dst); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION", err.Error())
		return false
	}
	return true
}
