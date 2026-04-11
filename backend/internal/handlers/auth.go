package handlers

import (
	"errors"
	"net/http"
	"strings"

	"taskflow/backend/internal/api"
	"taskflow/backend/internal/auth"
	"taskflow/backend/internal/store"

	"github.com/jackc/pgx/v5"
)

type Auth struct {
	Store     *store.Store
	JWTSecret []byte
}

type registerReq struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Auth) Register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := api.DecodeJSON(r, &req); err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = "is required"
	}
	if strings.TrimSpace(req.Email) == "" {
		fields["email"] = "is required"
	}
	if req.Password == "" {
		fields["password"] = "is required"
	} else if len(req.Password) < 8 {
		fields["password"] = "must be at least 8 characters"
	}
	if len(fields) > 0 {
		api.WriteValidation(w, fields)
		return
	}
	u, err := h.Store.CreateUser(r.Context(), strings.TrimSpace(req.Name), strings.TrimSpace(strings.ToLower(req.Email)), req.Password)
	if err != nil {
		if err == store.ErrDuplicateEmail {
			api.WriteValidation(w, map[string]string{"email": "already registered"})
			return
		}
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	token, err := auth.SignToken(h.JWTSecret, u.ID, u.Email)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusCreated, map[string]any{
		"token": token,
		"user": map[string]any{
			"id":    u.ID.String(),
			"name":  u.Name,
			"email": u.Email,
		},
	})
}

func (h *Auth) Login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := api.DecodeJSON(r, &req); err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(req.Email) == "" {
		fields["email"] = "is required"
	}
	if req.Password == "" {
		fields["password"] = "is required"
	}
	if len(fields) > 0 {
		api.WriteValidation(w, fields)
		return
	}
	u, hash, err := h.Store.UserByEmail(r.Context(), strings.TrimSpace(strings.ToLower(req.Email)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !store.CheckPassword(hash, req.Password) {
		api.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	token, err := auth.SignToken(h.JWTSecret, u.ID, u.Email)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user": map[string]any{
			"id":    u.ID.String(),
			"name":  u.Name,
			"email": u.Email,
		},
	})
}
