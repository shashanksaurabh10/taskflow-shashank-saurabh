package handlers

import (
	"net/http"
	"strings"

	"taskflow/backend/internal/api"
	"taskflow/backend/internal/config"
	"taskflow/backend/internal/middleware"
	"taskflow/backend/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Projects struct {
	Store *store.Store
}

func (h *Projects) List(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	page, limit, offset := config.ParsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("limit"))
	projects, total, err := h.Store.ListProjects(r.Context(), uid, page, limit, offset)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{
		"projects": projects,
		"page":     page,
		"limit":    limit,
		"total":    total,
	})
}

type createProjectReq struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

func (h *Projects) Create(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req createProjectReq
	if err := api.DecodeJSON(r, &req); err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		api.WriteValidation(w, map[string]string{"name": "is required"})
		return
	}
	p, err := h.Store.CreateProject(r.Context(), uid, strings.TrimSpace(req.Name), req.Description)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusCreated, p)
}

func (h *Projects) Get(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	okAccess, err := h.Store.UserHasProjectAccess(r.Context(), uid, pid)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	p, err := h.Store.GetProjectByID(r.Context(), pid)
	if err == store.ErrNotFound {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	tasks, err := h.Store.ListAllTasksForProject(r.Context(), pid)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if tasks == nil {
		tasks = []store.Task{}
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"description": p.Description,
		"owner_id":    p.OwnerID,
		"created_at":  p.CreatedAt,
		"tasks":       tasks,
	})
}

type patchProjectReq struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

func (h *Projects) Patch(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	owner, err := h.Store.UserOwnsProject(r.Context(), uid, pid)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !owner {
		api.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	var req patchProjectReq
	if err := api.DecodeJSON(r, &req); err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		api.WriteValidation(w, map[string]string{"name": "cannot be empty"})
		return
	}
	var namePtr *string
	if req.Name != nil {
		s := strings.TrimSpace(*req.Name)
		namePtr = &s
	}
	p, err := h.Store.UpdateProject(r.Context(), pid, namePtr, req.Description)
	if err == store.ErrNotFound {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusOK, p)
}

func (h *Projects) Delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	owner, err := h.Store.UserOwnsProject(r.Context(), uid, pid)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !owner {
		api.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err := h.Store.DeleteProject(r.Context(), pid); err != nil {
		if err == store.ErrNotFound {
			api.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Projects) Stats(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	okAccess, err := h.Store.UserHasProjectAccess(r.Context(), uid, pid)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	byStatus, byAssignee, err := h.Store.ProjectStats(r.Context(), pid)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{
		"counts_by_status":    byStatus,
		"counts_by_assignee": byAssignee,
	})
}
