package service

import (
	"fmt"
	"time"

	"csbs/backend/internal/models"
	"csbs/backend/internal/repository"
)

type AuditLogService interface {
	LogAction(userID uint, action, entityType string, entityID uint) error
	GetAllLogs() ([]string, error)
}

type auditLogServiceImpl struct {
	repo repository.AuditRepository
}

func NewAuditLogService(repo repository.AuditRepository) AuditLogService {
	return &auditLogServiceImpl{repo: repo}
}

func (s *auditLogServiceImpl) LogAction(userID uint, action, entityType string, entityID uint) error {
	log := &models.AuditLog{
		UserID:     userID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Timestamp:  time.Now(),
	}
	return s.repo.Create(log)
}

func (s *auditLogServiceImpl) GetAllLogs() ([]string, error) {
	entries, err := s.repo.GetAll()
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, fmt.Sprintf("%s user=%d action=%s entity=%s id=%d", entry.Timestamp.Format(time.RFC3339), entry.UserID, entry.Action, entry.EntityType, entry.EntityID))
	}
	return lines, nil
}
