package repository

import (
	"csbs/backend/internal/models"
	"errors"
	"time"

	"gorm.io/gorm"
)

type ReservationRepository interface {
	Create(reservation *models.Reservation) error
	GetByID(id uint) (*models.Reservation, error)
	GetByUserID(userID uint) ([]models.Reservation, error)
	GetAll() ([]models.Reservation, error)
	Update(reservation *models.Reservation) error
	Delete(id uint) error
	HasConflict(workspaceID uint, startTime, endTime time.Time) (bool, error)
	HasConflictExcluding(workspaceID uint, startTime, endTime time.Time, excludeID uint) (bool, error)
	GetUnavailableWorkspaceIDs(startTime, endTime time.Time) ([]uint, error)
	GetPendingReminders(kind string, now time.Time) ([]models.Reservation, error)
	MarkReminderSent(id uint, kind string) error
	GetReservationsBetween(from, to time.Time) ([]models.Reservation, error)
}
type reservationRepositoryImpl struct {
	db *gorm.DB
}

func NewReservationRepository(db *gorm.DB) ReservationRepository {
	return &reservationRepositoryImpl{db: db}
}
func (r *reservationRepositoryImpl) Create(reservation *models.Reservation) error {
	return r.saveSafely(reservation, true)
}

// GetByUserID — получить все бронирования пользователя
func (r *reservationRepositoryImpl) GetByUserID(userID uint) ([]models.Reservation, error) {
	var reservations []models.Reservation
	err := r.db.Where("user_id = ?", userID).
		Preload("Workspace").
		Preload("Workspace.Location").
		Preload("Tariff").
		Find(&reservations).Error
	return reservations, err
}

func (r *reservationRepositoryImpl) GetAll() ([]models.Reservation, error) {
	var reservations []models.Reservation
	err := r.db.
		Preload("User").
		Preload("Workspace").
		Preload("Workspace.Location").
		Preload("Tariff").
		Order("created_at desc").
		Find(&reservations).Error
	return reservations, err
}

// GetByID — получить бронирование по ID
func (r *reservationRepositoryImpl) GetByID(id uint) (*models.Reservation, error) {
	var reservation models.Reservation
	err := r.db.
		Preload("User").
		Preload("Workspace").
		Preload("Workspace.Location").
		Preload("Tariff").
		First(&reservation, id).Error
	if err != nil {
		return nil, err
	}
	return &reservation, nil
}

// Update — обновить бронирование
func (r *reservationRepositoryImpl) Update(reservation *models.Reservation) error {
	return r.saveSafely(reservation, false)
}

// Delete — удалить бронирование (мягкое удаление gorm.Model)
func (r *reservationRepositoryImpl) Delete(id uint) error {
	return r.db.Delete(&models.Reservation{}, id).Error
}

// HasConflict — проверить, нет ли пересечения по времени для данного места
func (r *reservationRepositoryImpl) HasConflict(workspaceID uint, startTime, endTime time.Time) (bool, error) {
	var count int64
	err := r.db.Model(&models.Reservation{}).
		Where("workspace_id = ? AND start_time < ? AND end_time > ? AND status != 'отменено'", workspaceID, endTime, startTime).
		Count(&count).Error
	return count > 0, err
}

// HasConflictExcluding — то же что HasConflict, но игнорирует бронь с указанным ID (для редактирования)
func (r *reservationRepositoryImpl) HasConflictExcluding(workspaceID uint, startTime, endTime time.Time, excludeID uint) (bool, error) {
	var count int64
	err := r.db.Model(&models.Reservation{}).
		Where("workspace_id = ? AND start_time < ? AND end_time > ? AND status != 'отменено' AND id != ?", workspaceID, endTime, startTime, excludeID).
		Count(&count).Error
	return count > 0, err
}

// GetUnavailableWorkspaceIDs возвращает массив ID рабочих мест, которые заняты в указанный промежуток
func (r *reservationRepositoryImpl) GetUnavailableWorkspaceIDs(startTime, endTime time.Time) ([]uint, error) {
	var ids []uint
	err := r.db.Model(&models.Reservation{}).
		Where("start_time < ? AND end_time > ? AND status != 'отменено'", endTime, startTime).
		Pluck("DISTINCT workspace_id", &ids).Error
	return ids, err
}

// GetPendingReminders ищет активные бронирования, которым пора отправить напоминание.
// kind = "24h" → старт ещё впереди и наступит не позже чем через 24 часа, флаг 24h не выставлен.
// kind = "3h"  → старт ещё впереди и наступит не позже чем через 3 часа, флаг 3h не выставлен.
// Окно «снизу не ограничено будущим» сознательно — если сервер был выключен и интервал пропущен,
// напоминание всё равно уйдёт, пока бронь не началась.
func (r *reservationRepositoryImpl) GetPendingReminders(kind string, now time.Time) ([]models.Reservation, error) {
	var (
		reservations []models.Reservation
		flagColumn   string
		threshold    time.Time
	)
	switch kind {
	case "24h":
		flagColumn = "notified_24h"
		threshold = now.Add(24 * time.Hour)
	case "3h":
		flagColumn = "notified_3h"
		threshold = now.Add(3 * time.Hour)
	default:
		return nil, nil
	}

	err := r.db.
		Preload("User").
		Preload("Workspace").
		Preload("Workspace.Location").
		Preload("Tariff").
		Where("status = ? AND start_time > ? AND start_time <= ? AND "+flagColumn+" = ?",
			"подтверждено", now, threshold, false).
		Find(&reservations).Error
	return reservations, err
}

// GetReservationsBetween возвращает все бронирования (кроме отменённых),
// у которых StartTime попадает в [from, to). Используется для аналитики/дашборда.
func (r *reservationRepositoryImpl) GetReservationsBetween(from, to time.Time) ([]models.Reservation, error) {
	var reservations []models.Reservation
	err := r.db.
		Preload("Workspace").
		Preload("Workspace.Location").
		Preload("Workspace.Category").
		Where("start_time >= ? AND start_time < ? AND status != ?", from, to, "отменено").
		Find(&reservations).Error
	return reservations, err
}

// MarkReminderSent проставляет флаг отправленного напоминания, чтобы не дублировать письма.
func (r *reservationRepositoryImpl) MarkReminderSent(id uint, kind string) error {
	var column string
	switch kind {
	case "24h":
		column = "notified_24h"
	case "3h":
		column = "notified_3h"
	default:
		return nil
	}
	return r.db.Model(&models.Reservation{}).
		Where("id = ?", id).
		Update(column, true).Error
}

// Every writer locks the destination workspace before checking conflicts and saving.
func (r *reservationRepositoryImpl) saveSafely(v *models.Reservation, create bool) error {
	if v.WorkspaceID == 0 || v.UserID == 0 || v.TariffID == 0 || !v.EndTime.After(v.StartTime) || v.StartTime.IsZero() {
		return errors.New("некорректные параметры брони")
	}
	if create && v.StartTime.Before(time.Now()) {
		return errors.New("нельзя бронировать прошедшее время")
	}
	if v.Status != "подтверждено" && v.Status != "отменено" && v.Status != "ожидание" {
		return errors.New("некорректный статус")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var ws models.Workspace
		if err := tx.Raw("SELECT * FROM workspaces WHERE id = ? AND deleted_at IS NULL FOR UPDATE", v.WorkspaceID).Scan(&ws).Error; err != nil {
			return err
		}
		if ws.ID == 0 {
			return errors.New("место не найдено")
		}
		var tariff models.Tariff
		if err := tx.First(&tariff, v.TariffID).Error; err != nil {
			return err
		}
		if tariff.LocationID != ws.LocationID || tariff.DurationMinutes <= 0 || v.EndTime.Sub(v.StartTime) != time.Duration(tariff.DurationMinutes)*time.Minute {
			return errors.New("тариф не соответствует месту или длительности брони")
		}
		if v.Status != "отменено" {
			var count int64
			if err := tx.Model(&models.Reservation{}).Where("workspace_id = ? AND start_time < ? AND end_time > ? AND status != ? AND id != ?", v.WorkspaceID, v.EndTime, v.StartTime, "отменено", v.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return errors.New("это место уже забронировано на выбранное время")
			}
		}
		if create {
			return tx.Omit("User", "Workspace", "Tariff").Create(v).Error
		}
		return tx.Omit("User", "Workspace", "Tariff").Save(v).Error
	})
}
