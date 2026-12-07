package handlers

import (
	"bytes"
	"csbs/backend/internal/models"
	"csbs/backend/internal/service"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"
)

type checkInService struct {
	service.ReservationService
	calls int
}

func (s *checkInService) CheckIn(_, _, _ uint, _, _, _ time.Time) (bool, error) {
	s.calls++
	return s.calls == 1, nil
}

func TestVerifyPass(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-with-at-least-32-characters")
	t.Setenv("PASS_VERIFIER_SECRET", "turnstile-secret-at-least-32-characters")
	svc := &checkInService{}
	h := NewReservationHandler(svc)
	now := time.Now()
	pass, err := signReservationPass(&models.Reservation{Model: gorm.Model{ID: 1}, UserID: 2, WorkspaceID: 3, StartTime: now.Add(-time.Minute), EndTime: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	future, _ := signReservationPass(&models.Reservation{Model: gorm.Model{ID: 1}, UserID: 2, WorkspaceID: 3, StartTime: now.Add(time.Hour), EndTime: now.Add(2 * time.Hour)})
	for _, tc := range []struct {
		name, token, auth string
		want              int
	}{
		{"wrong device secret", pass, "wrong", 401}, {"invalid token", "bad", "turnstile-secret-at-least-32-characters", 401}, {"too early", future, "turnstile-secret-at-least-32-characters", 401}, {"entry", pass, "turnstile-secret-at-least-32-characters", 200}, {"duplicate", pass, "turnstile-secret-at-least-32-characters", 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]string{"token": tc.token})
			r := httptest.NewRequest("POST", "/api/passes/verify", bytes.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+tc.auth)
			w := httptest.NewRecorder()
			h.VerifyPass(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
	if svc.calls != 2 {
		t.Fatalf("unexpected check-in calls: %d", svc.calls)
	}
}
