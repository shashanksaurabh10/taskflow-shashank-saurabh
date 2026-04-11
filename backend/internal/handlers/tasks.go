package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"taskflow/backend/internal/api"
	"taskflow/backend/internal/config"
	"taskflow/backend/internal/middleware"
	"taskflow/backend/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Tasks struct {
	Store *store.Store
}

var allowedStatuses = map[string]struct{}{
	"todo":         {},
	"in_progress": {},
	"done":         {},
}

var allowedPriorities = map[string]struct{}{
	"low":    {},
	"medium": {},
	"high":   {},
}

func (h *Tasks) ListByProject(w http.ResponseWriter, r *http.Request) {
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
	var status *string
	if s := r.URL.Query().Get("status"); s != "" {
		if _, ok := allowedStatuses[s]; !ok {
			api.WriteValidation(w, map[string]string{"status": "must be todo, in_progress, or done"})
			return
		}
		status = &s
	}
	var assignee *uuid.UUID
	if a := r.URL.Query().Get("assignee"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			api.WriteValidation(w, map[string]string{"assignee": "must be a valid uuid"})
			return
		}
		assignee = &id
	}
	page, limit, offset := config.ParsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("limit"))
	tasks, total, err := h.Store.ListTasksForProject(r.Context(), pid, status, assignee, limit, offset)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if tasks == nil {
		tasks = []store.Task{}
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{
		"tasks": tasks,
		"page":  page,
		"limit": limit,
		"total": total,
	})
}

type createTaskReq struct {
	Title       string  `json:"title"`
	Description *string `json:"description"`
	Priority    string  `json:"priority"`
	AssigneeID  *string `json:"assignee_id"`
	DueDate     *string `json:"due_date"`
}

func (h *Tasks) Create(w http.ResponseWriter, r *http.Request) {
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
	var req createTaskReq
	if err := api.DecodeJSON(r, &req); err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		api.WriteValidation(w, map[string]string{"title": "is required"})
		return
	}
	prio := store.PriorityMedium
	if req.Priority != "" {
		if _, ok := allowedPriorities[req.Priority]; !ok {
			api.WriteValidation(w, map[string]string{"priority": "must be low, medium, or high"})
			return
		}
		prio = store.TaskPriority(req.Priority)
	}
	var assignee *uuid.UUID
	if req.AssigneeID != nil && *req.AssigneeID != "" {
		id, err := uuid.Parse(*req.AssigneeID)
		if err != nil {
			api.WriteValidation(w, map[string]string{"assignee_id": "must be a valid uuid"})
			return
		}
		assignee = &id
	}
	t, err := h.Store.CreateTask(r.Context(), pid, uid, strings.TrimSpace(req.Title), req.Description, prio, assignee, req.DueDate)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusCreated, t)
}

type patchTaskReq struct {
	Title       *string          `json:"title"`
	Description *string          `json:"description"`
	Status      *string          `json:"status"`
	Priority    *string          `json:"priority"`
	AssigneeID  json.RawMessage  `json:"assignee_id"`
	DueDate     *string          `json:"due_date"`
}

func (h *Tasks) Patch(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	tid, err := uuid.Parse(chi.URLParam(r, "taskID"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	task, err := h.Store.GetTaskByID(r.Context(), tid)
	if err == store.ErrNotFound {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	okAccess, err := h.Store.UserHasProjectAccess(r.Context(), uid, task.ProjectID)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req patchTaskReq
	if err := api.DecodeJSON(r, &req); err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var title *string
	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			api.WriteValidation(w, map[string]string{"title": "cannot be empty"})
			return
		}
		s := strings.TrimSpace(*req.Title)
		title = &s
	}
	var st *store.TaskStatus
	if req.Status != nil {
		if _, ok := allowedStatuses[*req.Status]; !ok {
			api.WriteValidation(w, map[string]string{"status": "must be todo, in_progress, or done"})
			return
		}
		v := store.TaskStatus(*req.Status)
		st = &v
	}
	var prio *store.TaskPriority
	if req.Priority != nil {
		if _, ok := allowedPriorities[*req.Priority]; !ok {
			api.WriteValidation(w, map[string]string{"priority": "must be low, medium, or high"})
			return
		}
		v := store.TaskPriority(*req.Priority)
		prio = &v
	}
	assigneeSet := len(req.AssigneeID) > 0
	var assignee *uuid.UUID
	if assigneeSet {
		if string(req.AssigneeID) == "null" {
			assignee = nil
		} else {
			var s string
			if err := json.Unmarshal(req.AssigneeID, &s); err != nil {
				api.WriteValidation(w, map[string]string{"assignee_id": "invalid"})
				return
			}
			if s == "" {
				assignee = nil
			} else {
				id, err := uuid.Parse(s)
				if err != nil {
					api.WriteValidation(w, map[string]string{"assignee_id": "must be a valid uuid"})
					return
				}
				assignee = &id
			}
		}
	}
	out, err := h.Store.UpdateTask(r.Context(), tid, title, req.Description, st, prio, assigneeSet, assignee, req.DueDate)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (h *Tasks) Delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserID(r.Context())
	if !ok {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	tid, err := uuid.Parse(chi.URLParam(r, "taskID"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	task, err := h.Store.GetTaskByID(r.Context(), tid)
	if err == store.ErrNotFound {
		api.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	owner, err := h.Store.UserOwnsProject(r.Context(), uid, task.ProjectID)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !owner && task.CreatorID != uid {
		api.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err := h.Store.DeleteTask(r.Context(), tid); err != nil {
		if err == store.ErrNotFound {
			api.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
