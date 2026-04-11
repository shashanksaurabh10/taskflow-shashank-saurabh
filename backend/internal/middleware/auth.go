package middleware

import (
	"context"
	"net/http"
	"strings"

	"taskflow/backend/internal/api"
	"taskflow/backend/internal/auth"

	"github.com/google/uuid"
)

type ctxKey int

const userIDKey ctxKey = 1

func UserID(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(userIDKey).(uuid.UUID)
	return v, ok
}

func JWT(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			parts := strings.SplitN(h, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				api.WriteError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			raw := strings.TrimSpace(parts[1])
			if raw == "" {
				api.WriteError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			claims, err := auth.ParseToken(secret, raw)
			if err != nil {
				api.WriteError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
