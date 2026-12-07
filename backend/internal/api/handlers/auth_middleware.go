package handlers

import (
	"context"
	"csbs/backend/internal/api/middleware"
	"csbs/backend/internal/models"
	"csbs/backend/internal/security"
	"errors"
	"net/http"
	"strings"
)

// ConfigureAuth is called once before serving requests. Authorization is checked against the database.
var lookupAuthUser func(uint) (*models.User, error)
var revokeAuthUser func(uint) error

func ConfigureAuth(lookup func(uint) (*models.User, error), revoke func(uint) error) {
	lookupAuthUser = lookup
	revokeAuthUser = revoke
}
func authenticatedUser(r *http.Request) (*models.User, error) {
	value := ""
	if c, err := r.Cookie("auth_token"); err == nil {
		value = c.Value
	} else {
		header := r.Header.Get("Authorization")
		if strings.HasPrefix(header, "Bearer ") {
			value = strings.TrimPrefix(header, "Bearer ")
		}
	}
	claims, err := security.Parse(value)
	if err != nil {
		return nil, err
	}
	if lookupAuthUser == nil {
		return nil, errors.New("authentication unavailable")
	}
	user, err := lookupAuthUser(claims.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil || (user.Status != "активен" && user.Status != "активирован") || user.SessionVersion != claims.Version || user.Role.Name != claims.Role {
		return nil, errors.New("session revoked")
	}
	return user, nil
}
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := authenticatedUser(r)
		if err != nil {
			http.Error(w, "Требуется авторизация", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), middleware.UserIDKey, user.ID)
		ctx = context.WithValue(ctx, middleware.UserRoleKey, user.Role.Name)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
