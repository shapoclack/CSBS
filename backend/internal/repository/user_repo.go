package repository

import (
	"csbs/backend/internal/models"
	"errors"
	"time"

	"gorm.io/gorm"
)

type UserRepository interface {
	Create(user *models.User) error
	FindByEmail(email string) (*models.User, error)
	FindByID(id uint) (*models.User, error)
	FindRoleByName(name string) (*models.Role, error)
	GetAll() ([]models.User, error)
	Update(user *models.User) error
	UpdateColumn(id uint, column string, value interface{}) error
	SaveResetToken(id uint, token string, expiry time.Time) error
	FindByResetToken(token string) (*models.User, error)
	ClearResetToken(id uint) error
	ConsumeResetToken(id uint, token, hash string) error
	RevokeSessions(id uint) error
}

type userRepositoryImpl struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepositoryImpl{db: db}
}

func (r *userRepositoryImpl) Create(user *models.User) error {
	return r.db.Create(user).Error
}

func (r *userRepositoryImpl) FindByEmail(email string) (*models.User, error) {
	var user models.User
	err := r.db.Preload("Role").Where("email = ?", email).First(&user).Error
	if err != nil {
		return &user, err
	}
	return &user, nil
}

func (r *userRepositoryImpl) FindByID(id uint) (*models.User, error) {
	var user models.User
	err := r.db.Preload("Role").First(&user, id).Error
	return &user, err
}

func (r *userRepositoryImpl) FindRoleByName(name string) (*models.Role, error) {
	var role models.Role
	err := r.db.Where("name = ?", name).First(&role).Error
	return &role, err
}

func (r *userRepositoryImpl) GetAll() ([]models.User, error) {
	var users []models.User
	// Вытаскиваем всех юзеров вместе с их ролями, не показывая хэши паролей
	err := r.db.Preload("Role").Omit("password_hash").Find(&users).Error
	return users, err
}

func (r *userRepositoryImpl) Update(user *models.User) error {
	return r.db.Save(user).Error
}

func (r *userRepositoryImpl) UpdateColumn(id uint, column string, value interface{}) error {
	updates := map[string]interface{}{column: value}
	if column == "role_id" {
		updates["session_version"] = gorm.Expr("session_version + 1")
	}
	return r.db.Model(&models.User{}).Where("id = ?", id).Updates(updates).Error
}

func (r *userRepositoryImpl) SaveResetToken(id uint, token string, expiry time.Time) error {
	return r.db.Model(&models.User{}).Where("id = ?", id).Updates(map[string]interface{}{
		"reset_token":        token,
		"reset_token_expiry": expiry,
	}).Error
}

func (r *userRepositoryImpl) FindByResetToken(token string) (*models.User, error) {
	var user models.User
	err := r.db.Where("reset_token = ?", token).First(&user).Error
	return &user, err
}

func (r *userRepositoryImpl) ClearResetToken(id uint) error {
	return r.db.Model(&models.User{}).Where("id = ?", id).Updates(map[string]interface{}{
		"reset_token":        "",
		"reset_token_expiry": nil,
	}).Error
}

func (r *userRepositoryImpl) RevokeSessions(id uint) error {
	return r.db.Model(&models.User{}).Where("id = ?", id).Update("session_version", gorm.Expr("session_version + 1")).Error
}
func (r *userRepositoryImpl) ConsumeResetToken(id uint, token, hash string) error {
	result := r.db.Model(&models.User{}).Where("id = ? AND reset_token = ? AND reset_token_expiry > ?", id, token, time.Now()).Updates(map[string]interface{}{
		"password_hash": hash, "reset_token": "", "reset_token_expiry": nil, "session_version": gorm.Expr("session_version + 1"),
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("недействительный или истёкший токен")
	}
	return nil
}
