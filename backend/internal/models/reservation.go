package models

import (
	"time"

	"gorm.io/gorm"
)

type Reservation struct {
	gorm.Model

	UserID uint
	User   User `gorm:"foreignKey:UserID"`

	WorkspaceID uint
	Workspace   Workspace `gorm:"foreignKey:WorkspaceID"`

	TariffID      uint
	Tariff        Tariff     `gorm:"foreignKey:TariffID"`
	StartTime     time.Time  `gorm:"not null"`
	EndTime       time.Time  `gorm:"not null"`
	Status        string     `gorm:"size:255;not null"`
	CheckedInAt   *time.Time `json:"checked_in_at"`
	ReviewRating  *int       `json:"review_rating"`
	ReviewComment string     `gorm:"size:2000" json:"review_comment"`
	CreatedAt     time.Time  `gorm:"not null"`
	UpdatedAt     time.Time  `gorm:"not null"`

	// Флаги напоминаний на почту: за сутки и за 3 часа до начала брони.
	// Нужны, чтобы крон-сервис не слал одно и то же письмо повторно.
	Notified24h bool `gorm:"column:notified_24h;default:false"`
	Notified3h  bool `gorm:"column:notified_3h;default:false"`
}
