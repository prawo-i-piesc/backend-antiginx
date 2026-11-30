package models

import (
	"time"

	"github.com/google/uuid"
)

// Notification to powiadomienie w dzwonku: zakończony skan z harmonogramu
// albo skan, po którym ryzyko witryny wzrosło. Jedno na skan, więc ponowione
// dostarczenie wiadomości końcowej nie tworzy drugiego.
type Notification struct {
	ID     uuid.UUID `gorm:"type:uuid;primary_key" json:"id"`
	UserID uuid.UUID `gorm:"type:uuid;not null;index:idx_notifications_user_created,priority:1" json:"-"`
	// Kaskada jak przy preferencjach: usunięcie konta zabiera jego powiadomienia.
	User       User       `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
	ScanID     uuid.UUID  `gorm:"type:uuid;uniqueIndex" json:"scan_id"`
	ScheduleID *uuid.UUID `gorm:"type:uuid" json:"schedule_id"`
	TargetURL  string     `json:"target_url"`
	// ScanStatus to stan, w jakim skan się skończył: COMPLETED albo FAILED.
	ScanStatus string `json:"scan_status"`
	// Risk i PreviousRisk są puste, gdy skan nie ma wyniku testu albo gdy
	// witryna nie była wcześniej skanowana.
	Risk         *int       `json:"risk"`
	PreviousRisk *int       `json:"previous_risk"`
	CreatedAt    time.Time  `gorm:"index:idx_notifications_user_created,priority:2" json:"created_at"`
	ReadAt       *time.Time `json:"read_at"`
	Favicon      *string    `gorm:"-" json:"favicon"`
}
