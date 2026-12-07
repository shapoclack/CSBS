package handlers

import (
	"csbs/backend/internal/api/middleware"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"time"
)

func reservationID(r *http.Request) (uint, error) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	return uint(id), err
}
func (h *ReservationHandler) manageOwn(w http.ResponseWriter, r *http.Request) {
	id, err := reservationID(r)
	if err != nil || id == 0 {
		http.Error(w, "Некорректный ID", 400)
		return
	}
	var req struct {
		Action      string `json:"action"`
		WorkspaceID uint   `json:"workspace_id"`
		TariffID    uint   `json:"tariff_id"`
		StartTime   string `json:"start_time"`
		EndTime     string `json:"end_time"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || (req.Action != "change" && req.Action != "cancel") {
		http.Error(w, "Некорректный запрос", 400)
		return
	}
	var start, end time.Time
	if req.Action == "change" {
		start, err = time.Parse(time.RFC3339, req.StartTime)
		if err != nil {
			http.Error(w, "Некорректное начало", 400)
			return
		}
		end, err = time.Parse(time.RFC3339, req.EndTime)
		if err != nil {
			http.Error(w, "Некорректное окончание", 400)
			return
		}
	}
	if err := h.service.ManageOwn(id, r.Context().Value(middleware.UserIDKey).(uint), req.WorkspaceID, req.TariffID, start, end, req.Action == "cancel"); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *ReservationHandler) reviewOwn(w http.ResponseWriter, r *http.Request) {
	id, err := reservationID(r)
	if err != nil || id == 0 {
		http.Error(w, "Некорректный ID", 400)
		return
	}
	var req struct {
		Rating  int    `json:"rating"`
		Comment string `json:"comment"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, "Некорректный запрос", 400)
		return
	}
	if err := h.service.ReviewOwn(id, r.Context().Value(middleware.UserIDKey).(uint), req.Rating, req.Comment); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
