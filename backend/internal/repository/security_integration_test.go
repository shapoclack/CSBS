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
	fixtureName := "test-" + time.Now().Format("20060102150405.000000000")
	loc := models.Location{Name: fixtureName, Address: "test"}
	if err = db.Create(&loc).Error; err != nil {
		t.Fatal(err)
	}
	category := models.WorkspaceCategory{Name: fixtureName}
	if err = db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	ws := models.Workspace{NameOrNumber: "test", LocationID: loc.ID, CategoryID: category.ID, Capacity: 1}
	if err = db.Create(&ws).Error; err != nil {
		t.Fatal(err)
	}
	tariff := models.Tariff{Name: "hour", LocationID: loc.ID, DurationMinutes: 60, Price: 100}
	if err = db.Create(&tariff).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewReservationRepository(db)
	t.Run("self service ownership and reviews", func(t *testing.T) {
		start := time.Now().Add(72 * time.Hour).Truncate(time.Second)
		booking := models.Reservation{UserID: user.ID, WorkspaceID: ws.ID, TariffID: tariff.ID, StartTime: start, EndTime: start.Add(time.Hour), Status: "подтверждено"}
		if err := db.Create(&booking).Error; err != nil {
			t.Fatal(err)
		}
		if err := repo.ManageOwn(booking.ID, user.ID+100000, ws.ID, tariff.ID, start.Add(time.Hour), start.Add(2*time.Hour), false); err == nil {
			t.Fatal("changed another user's booking")
		}
		if err := repo.ReviewOwn(booking.ID, user.ID, 5, "good"); err == nil {
			t.Fatal("reviewed future booking")
		}
		if err := repo.ManageOwn(booking.ID, user.ID, ws.ID, tariff.ID, start.Add(time.Hour), start.Add(2*time.Hour), false); err != nil {
			t.Fatal(err)
		}
		if err := repo.ManageOwn(booking.ID, user.ID, 0, 0, time.Time{}, time.Time{}, true); err != nil {
			t.Fatal(err)
		}
		if err := repo.ManageOwn(booking.ID, user.ID, 0, 0, time.Time{}, time.Time{}, true); err == nil {
			t.Fatal("cancelled twice")
		}
		past := time.Now().Add(-2 * time.Hour)
		visited := models.Reservation{UserID: user.ID, WorkspaceID: ws.ID, TariffID: tariff.ID, StartTime: past, EndTime: past.Add(time.Hour), Status: "подтверждено", CheckedInAt: &past}
		if err := db.Create(&visited).Error; err != nil {
			t.Fatal(err)
		}
		if err := repo.ReviewOwn(visited.ID, user.ID, 5, "good"); err != nil {
			t.Fatal(err)
		}
		if err := repo.ReviewOwn(visited.ID, user.ID, 1, "again"); err == nil {
			t.Fatal("accepted duplicate review")
		}
	})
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
