package handlers

import (
	"csbs/backend/internal/models"
	"csbs/backend/internal/security"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSessionRevocation(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-with-at-least-32-characters")
	oldLookup, oldRevoke := lookupAuthUser, revokeAuthUser
	defer ConfigureAuth(oldLookup, oldRevoke)
	user := &models.User{Model: gorm.Model{ID: 7}, Status: "активен", Role: models.Role{Name: "user"}}
	ConfigureAuth(func(uint) (*models.User, error) { return user, nil }, func(uint) error { user.SessionVersion++; return nil })
	token, _ := security.Sign(jwt.MapClaims{"user_id": 7, "role": "user", "version": 0, "purpose": "auth", "iss": "csbs", "aud": "csbs-api", "exp": time.Now().Add(time.Hour).Unix()})
	h := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	check := func(want int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
	check(204)
	user.Status = "заблокирован"
	check(401)
	user.Status = "активен"
	user.Role.Name = "cowork_admin"
	check(401)
	user.Role.Name = "user"
	r := httptest.NewRequest("POST", "/logout", nil)
	r.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	w := httptest.NewRecorder()
	(&UserHandler{}).logout(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	check(401)
}
func TestSensitiveFieldsNeverSerialized(t *testing.T) {
	value := models.Reservation{User: models.User{PasswordHash: "password-secret", ResetToken: "reset-secret", SessionVersion: 42}}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"PasswordHash", "ResetToken", "SessionVersion", "password-secret", "reset-secret"} {
		if strings.Contains(string(data), s) {
			t.Fatalf("leaked %s", s)
		}
	}
}
