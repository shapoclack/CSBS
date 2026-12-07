package service

import (
	"crypto/rand"
	"csbs/backend/internal/models"
	"csbs/backend/internal/repository"
	"csbs/backend/internal/security"
	"csbs/backend/pkg/email"
	"csbs/backend/pkg/logger"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type UserService interface {
	Register(name, email, phone, password, requestedRole string) (*models.User, error)
	Login(email, password string) (string, error)
	GetUserByID(id uint) (*models.User, error)
	GetAllUsers() ([]models.User, error)
	UpdateUserStatus(id uint, status string) error
	UpdateUserRole(id uint, roleName string) error
	ForgotPassword(userEmail string) error
	ResetPassword(token, newPassword string) error
}

type userServiceImpl struct {
	repo        repository.UserRepository
	auditRepo   repository.AuditRepository
	emailSender *email.Sender
	appURL      string
}

func NewUserService(repo repository.UserRepository, auditRepo repository.AuditRepository, emailSender *email.Sender, appURL string) UserService {
	return &userServiceImpl{repo: repo, auditRepo: auditRepo, emailSender: emailSender, appURL: appURL}
}

func (s *userServiceImpl) Register(name, email, phone, password, requestedRole string) (*models.User, error) {
	email = strings.TrimSpace(email)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		return nil, errors.New("некорректный email")
	}
	if len(password) < 8 || len(password) > 72 || len(name) == 0 || len(name) > 255 || len(email) > 255 || len(phone) > 50 {
		return nil, errors.New("проверьте имя, email и пароль (8–72 байта)")
	}
	logger.Info.Println("Service: registration attempt")
	// 1. Чекнуть, свободен ли email (иначе будет дубль в базе)
	existing, _ := s.repo.FindByEmail(email)
	if existing.ID != 0 {
		logger.Warn.Printf("Service: Registration failed, email %s already in use", email)
		return nil, errors.New("пользователь с таким email уже существует")
	}
	// 2. Обязательно хэшируем пароль, в открытом виде хранить нельзя!
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	// 3. Новые регистрации всегда получают обычную роль.
	// Повышение до cowork_admin/system_admin — только через админку или SQL.
	_ = requestedRole
	role, err := s.repo.FindRoleByName(models.RoleUser)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		FullName:     name,
		Email:        email,
		Phone:        phone,
		PasswordHash: string(hashedPassword),
		Status:       "активен",
		RoleID:       &role.ID,
	}
	err = s.repo.Create(user)
	if err == nil {
		logger.Info.Printf("Service: Successfully registered user with email: %s", email)
	} else {
		logger.Error.Printf("Service: Failed to register user %s: %v", email, err)
	}
	return user, err
}

func (s *userServiceImpl) Login(email, password string) (string, error) {
	logger.Info.Printf("Service: Login attempt for email: %s", email)
	// 1. Пытаемся найти юзера по email в БД
	user, err := s.repo.FindByEmail(email)
	if err != nil {
		logger.Warn.Printf("Service: Login failed for %s - user not found", email)
		return "", errors.New("неверный email или пароль")
	}
	if user.Status != "активен" && user.Status != "активирован" {
		return "", errors.New("неверный email или пароль")
	}
	// 2. Проверяем пароль (сравниваем хэши через bcrypt)
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
	if err != nil {
		logger.Warn.Printf("Service: Login failed for %s - invalid password", email)
		return "", errors.New("неверный email или пароль")
	}
	logger.Info.Printf("Service: User %s logged in successfully", email)
	// 3. Выпускаем JWT токен, чтобы фронт мог с ним ходить по ручкам API
	tokenString, err := security.Sign(jwt.MapClaims{
		"user_id": user.ID, "role": user.Role.Name, "version": user.SessionVersion,
		"purpose": "auth", "iss": "csbs", "aud": "csbs-api",
		"iat": time.Now().Unix(), "exp": time.Now().Add(security.Lifetime).Unix(),
	})
	if err != nil {
		return "", err
	}
	return tokenString, nil
}

func (s *userServiceImpl) GetUserByID(id uint) (*models.User, error) {
	logger.Info.Printf("Service: Fetching user by ID: %d", id)
	user, err := s.repo.FindByID(id)
	if err != nil {
		return nil, errors.New("пользователь не найден")
	}
	// Затираем хэш пароля перед отправкой на фронт, чтобы не спалить данные
	user.PasswordHash = ""
	return user, nil
}

func (s *userServiceImpl) GetAllUsers() ([]models.User, error) {
	logger.Info.Println("Service: Requesting all users")
	return s.repo.GetAll()
}

func (s *userServiceImpl) UpdateUserStatus(id uint, status string) error {
	user, err := s.repo.FindByID(id)
	if err != nil {
		return err
	}
	if status != "активен" && status != "заблокирован" {
		return errors.New("некорректный статус")
	}
	user.Status = status
	user.SessionVersion++
	err = s.repo.Update(user)
	if err == nil {
		s.auditRepo.Create(&models.AuditLog{
			Action:     "Update Status",
			EntityType: "User",
			EntityID:   id,
			Timestamp:  time.Now(),
		})
	}
	return err
}

func (s *userServiceImpl) UpdateUserRole(id uint, roleName string) error {
	user, err := s.repo.FindByID(id)
	if err != nil {
		return err
	}

	newRole, err := s.repo.FindRoleByName(roleName)
	if err != nil {
		return errors.New("такой роли не существует")
	}

	logger.Info.Printf("Service: Updating role for user %d from role_id=%v to role_id=%d (%s)", id, user.RoleID, newRole.ID, roleName)

	err = s.repo.UpdateColumn(id, "role_id", newRole.ID)
	if err == nil {
		s.auditRepo.Create(&models.AuditLog{
			Action:     "Update Role",
			EntityType: "User",
			EntityID:   id,
			Timestamp:  time.Now(),
		})
	}
	return err
}

func (s *userServiceImpl) ForgotPassword(userEmail string) error {
	user, err := s.repo.FindByEmail(userEmail)
	if err != nil || user.ID == 0 {
		// Don't reveal if the email exists
		return nil
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	token := hex.EncodeToString(tokenBytes)
	expiry := time.Now().Add(time.Hour)

	if err := s.repo.SaveResetToken(user.ID, security.HashToken(token), expiry); err != nil {
		return err
	}

	appURL := s.appURL
	if appURL == "" {
		appURL = "http://localhost:5173"
	}
	resetURL := fmt.Sprintf("%s/reset-password?token=%s", appURL, token)

	// Never log reset tokens or links.
	logger.Info.Println("Password reset requested")

	if s.emailSender != nil && s.emailSender.Configured() {
		if err := s.emailSender.SendPasswordReset(userEmail, resetURL); err != nil {
			// Keep the response independent of account existence.
			logger.Warn.Println("Password reset email delivery failed")
		}
	}
	return nil
}

func (s *userServiceImpl) ResetPassword(token, newPassword string) error {
	if token == "" {
		return errors.New("токен не указан")
	}
	if len(newPassword) < 8 || len(newPassword) > 72 {
		return errors.New("пароль должен содержать минимум 8 символов")
	}

	user, err := s.repo.FindByResetToken(security.HashToken(token))
	if err != nil || user.ID == 0 {
		return errors.New("недействительный или истёкший токен")
	}
	if user.ResetTokenExpiry == nil || time.Now().After(*user.ResetTokenExpiry) {
		return errors.New("недействительный или истёкший токен")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return s.repo.ConsumeResetToken(user.ID, security.HashToken(token), string(hashed))
}
