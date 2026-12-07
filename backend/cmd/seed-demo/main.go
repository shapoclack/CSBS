// seed-demo populates an explicitly named development database, never the main database.
package main

import (
	"csbs/backend/internal/models"
	"fmt"
	"log"
	"os"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	dsn := os.Getenv("CSBS_DEMO_DATABASE_DSN")
	if dsn == "" {
		log.Fatal("CSBS_DEMO_DATABASE_DSN is required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	var name string
	if err = db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name != "csbs_demo" {
		log.Fatal("seed is restricted to database csbs_demo")
	}
	if err = db.AutoMigrate(&models.Role{}, &models.User{}, &models.Location{}, &models.WorkspaceCategory{}, &models.Workspace{}, &models.Tariff{}, &models.Reservation{}); err != nil {
		log.Fatal(err)
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		role := models.Role{Name: models.RoleCoworkAdmin}
		if err := tx.Where("name = ?", role.Name).FirstOrCreate(&role).Error; err != nil {
			return err
		}
		password, err := bcrypt.GenerateFromPassword([]byte("DemoCSBS2026!"), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		user := models.User{FullName: "Демо-клиент", Email: "demo-admin@example.test", PasswordHash: string(password), Status: "активен", RoleID: &role.ID}
		if err := tx.Where("email = ?", user.Email).FirstOrCreate(&user).Error; err != nil {
			return err
		}
		loc := models.Location{Name: "Демо-коворкинг", Address: "Тестовая локация"}
		if err := tx.Where("name = ?", loc.Name).FirstOrCreate(&loc).Error; err != nil {
			return err
		}
		cat := models.WorkspaceCategory{Name: "Демо-места", Description: "Тестовая категория"}
		if err := tx.Where("name = ?", cat.Name).FirstOrCreate(&cat).Error; err != nil {
			return err
		}
		ws := models.Workspace{NameOrNumber: "Демо A1", LocationID: loc.ID, CategoryID: cat.ID, Capacity: 1, IsActive: true}
		if err := tx.Where("name_or_number = ? AND location_id = ?", ws.NameOrNumber, loc.ID).FirstOrCreate(&ws).Error; err != nil {
			return err
		}
		tariff := models.Tariff{Name: "Демо: 1 час", LocationID: loc.ID, DurationMinutes: 60, Price: 100}
		if err := tx.Where("name = ? AND location_id = ?", tariff.Name, loc.ID).FirstOrCreate(&tariff).Error; err != nil {
			return err
		}
		reviews := []struct {
			rating int
			text   string
		}{{5, "Демонстрационный отзыв: удобное рабочее место и тихая атмосфера."}, {4, "Демонстрационный отзыв: понравилась переговорная, вернусь снова."}, {5, "Демонстрационный отзыв: быстрый вход и приветливый персонал."}}
		for i, review := range reviews {
			var count int64
			if err := tx.Model(&models.Reservation{}).Where("user_id = ? AND review_comment = ?", user.ID, review.text).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			start := time.Now().Add(-time.Duration(i+1) * 24 * time.Hour).Truncate(time.Second)
			checkin := start.Add(5 * time.Minute)
			rating := review.rating
			res := models.Reservation{UserID: user.ID, WorkspaceID: ws.ID, TariffID: tariff.ID, StartTime: start, EndTime: start.Add(time.Hour), Status: "подтверждено", CheckedInAt: &checkin, ReviewRating: &rating, ReviewComment: review.text}
			if err := tx.Create(&res).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Demo data ready: demo-admin@example.test / DemoCSBS2026!")
}
