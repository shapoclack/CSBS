package repository

import (
	"csbs/backend/internal/models"
	"csbs/backend/internal/security"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Use an isolated empty database: migrations and fixtures are written here.
func TestSecurityPostgres(t *testing.T) {
	dsn := os.Getenv("CSBS_TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("set CSBS_TEST_DATABASE_DSN to an isolated test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&models.Role{}, &models.User{}, &models.Location{}, &models.WorkspaceCategory{}, &models.Workspace{}, &models.Tariff{}, &models.Reservation{}); err != nil {
		t.Fatal(err)
	}
	user := models.User{FullName: "security test", Email: time.Now().Format("150405.000000000") + "@test.invalid", PasswordHash: "old-hash", Status: "активен"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	loc := models.Location{Name: "test", Address: "test"}
	db.Create(&loc)
	category := models.WorkspaceCategory{Name: "test"}
	db.Create(&category)
	ws := models.Workspace{NameOrNumber: "test", LocationID: loc.ID, CategoryID: category.ID, Capacity: 1}
	db.Create(&ws)
	tariff := models.Tariff{Name: "hour", LocationID: loc.ID, DurationMinutes: 60, Price: 100}
	db.Create(&tariff)
	repo := NewReservationRepository(db)
	t.Run("concurrent bookings have exactly one winner", func(t *testing.T) {
		var success atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		from := time.Now().Add(24 * time.Hour).Truncate(time.Second)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				v := models.Reservation{UserID: user.ID, WorkspaceID: ws.ID, TariffID: tariff.ID, StartTime: from, EndTime: from.Add(time.Hour), Status: "подтверждено"}
				if repo.Create(&v) == nil {
					success.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		if success.Load() != 1 {
			t.Fatalf("got %d successful bookings", success.Load())
		}
	})
	t.Run("invalid tariff duration rejected", func(t *testing.T) {
		from := time.Now().Add(48 * time.Hour)
		v := models.Reservation{UserID: user.ID, WorkspaceID: ws.ID, TariffID: tariff.ID, StartTime: from, EndTime: from.Add(8 * time.Hour), Status: "подтверждено"}
		if repo.Create(&v) == nil {
			t.Fatal("accepted 8 hours on 1 hour tariff")
		}
	})
	users := NewUserRepository(db)
	t.Run("reset token consumed once and sessions revoked", func(t *testing.T) {
		token := security.HashToken("test-random-reset-token")
		if err := users.SaveResetToken(user.ID, token, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		var success atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if users.ConsumeResetToken(user.ID, token, "new-hash") == nil {
					success.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		if success.Load() != 1 {
			t.Fatalf("reset succeeded %d times", success.Load())
		}
		updated, err := users.FindByID(user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if updated.ResetToken != "" || updated.SessionVersion != 1 || updated.PasswordHash != "new-hash" {
			t.Fatal("reset did not clear token and revoke sessions")
		}
	})
}
