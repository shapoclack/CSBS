package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"csbs/backend/internal/security"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type passClaims struct {
	Purpose       string `json:"purpose"`
	ReservationID uint   `json:"reservation_id"`
	UserID        uint   `json:"user_id"`
	WorkspaceID   uint   `json:"workspace_id"`
	StartTime     int64  `json:"start_time"`
	jwt.RegisteredClaims
}

// VerifyPass is called by a trusted turnstile using its own bearer credential.
func (h *ReservationHandler) VerifyPass(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("PASS_VERIFIER_SECRET")
	if len(secret) < 32 {
		http.Error(w, "Проверка пропусков не настроена", http.StatusServiceUnavailable)
		return
	}
	auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	expectedHash, suppliedHash := sha256.Sum256([]byte(secret)), sha256.Sum256([]byte(auth))
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || subtle.ConstantTimeCompare(expectedHash[:], suppliedHash[:]) != 1 {
		http.Error(w, "Нет доступа", http.StatusUnauthorized)
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
		http.Error(w, "Некорректный запрос", http.StatusBadRequest)
		return
	}
	key, err := security.Key()
	if err != nil {
		http.Error(w, "Ошибка сервера", http.StatusInternalServerError)
		return
	}
	claims := &passClaims{}
	token, err := jwt.ParseWithClaims(req.Token, claims, func(*jwt.Token) (interface{}, error) { return key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("csbs"), jwt.WithAudience("csbs-checkin"))
	if err != nil || !token.Valid || claims.Purpose != "checkin" || claims.ReservationID == 0 || claims.UserID == 0 || claims.WorkspaceID == 0 || claims.NotBefore == nil || claims.ExpiresAt == nil || claims.StartTime != claims.NotBefore.Unix() {
		http.Error(w, "Недействительный пропуск", http.StatusUnauthorized)
		return
	}
	now := time.Now().UTC()
	ok, err := h.service.CheckIn(claims.ReservationID, claims.UserID, claims.WorkspaceID, time.Unix(claims.StartTime, 0), claims.ExpiresAt.Time, now)
	if err != nil {
		http.Error(w, "Ошибка сервера", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "Проход недоступен или уже зарегистрирован", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"allowed": true, "reservation_id": claims.ReservationID, "checked_in_at": now})
}
