// Package notifications tworzy powiadomienia o zakończonych skanach konta.
//
// Powiadomienie powstaje, gdy skan konta się kończy i:
//   - pochodzi z harmonogramu (zakończony albo nieudany), bo użytkownik go nie
//     zlecał i nie patrzył, jak trwa;
//   - albo zakończył się z wyższym ryzykiem niż poprzedni zakończony skan tego
//     samego adresu na tym koncie.
//
// Darmowe skany nie mają właściciela, więc powiadomień nie dostają.
package notifications

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/prawo-i-piesc/backend/internal/models"
	"github.com/prawo-i-piesc/backend/internal/stats"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Record zapisuje powiadomienia dla skanów, które właśnie się skończyły.
// Skany w toku, darmowe i nieistniejące pomija. Wywoływane po zatwierdzeniu
// zapisu wyników, więc ich błąd nie cofa wyników; zwraca go tylko do logu.
func Record(ctx context.Context, db *gorm.DB, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	db = db.WithContext(ctx)

	var scans []models.PremiumScan
	if err := db.Where("id IN ? AND status IN ?", ids, []string{models.ScanStatusCompleted, models.ScanStatusFailed}).
		Find(&scans).Error; err != nil {
		return err
	}
	if len(scans) == 0 {
		return nil
	}

	finished := make([]uuid.UUID, 0, len(scans))
	for _, scan := range scans {
		finished = append(finished, scan.ID)
	}
	risks, err := stats.ScanRisks(db, finished)
	if err != nil {
		return err
	}

	var errs []error
	for _, scan := range scans {
		note, err := build(db, scan, risks)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if note == nil {
			continue
		}
		// Ponowiona paczka trafia tu drugi raz; unikalny scan_id to wyłapuje.
		if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "scan_id"}}, DoNothing: true}).
			Create(note).Error; err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// build zwraca powiadomienie dla skanu albo nil, gdy nie ma o czym mówić.
func build(db *gorm.DB, scan models.PremiumScan, risks map[uuid.UUID]int) (*models.Notification, error) {
	var risk *int
	if value, ok := risks[scan.ID]; ok && scan.Status == models.ScanStatusCompleted {
		risk = &value
	}

	var previous *int
	if risk != nil {
		var err error
		if previous, err = previousRisk(db, scan); err != nil {
			return nil, err
		}
	}

	scheduled := scan.ScheduleID != nil
	worse := risk != nil && previous != nil && *risk > *previous
	if !scheduled && !worse {
		return nil, nil
	}

	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	createdAt := time.Now()
	if scan.CompletedAt != nil {
		createdAt = *scan.CompletedAt
	}
	return &models.Notification{
		ID:           id,
		UserID:       scan.UserID,
		ScanID:       scan.ID,
		ScheduleID:   scan.ScheduleID,
		TargetURL:    scan.TargetURL,
		ScanStatus:   scan.Status,
		Risk:         risk,
		PreviousRisk: previous,
		CreatedAt:    createdAt,
	}, nil
}

// previousRisk to ryzyko ostatniego wcześniejszego zakończonego skanu tego
// samego adresu na tym koncie, albo nil, gdy takiego nie ma.
func previousRisk(db *gorm.DB, scan models.PremiumScan) (*int, error) {
	var before models.PremiumScan
	err := db.Where("user_id = ? AND target_url = ? AND status = ? AND id <> ? AND created_at < ?",
		scan.UserID, scan.TargetURL, models.ScanStatusCompleted, scan.ID, scan.CreatedAt).
		Order("created_at DESC").
		Limit(1).
		Find(&before).Error
	if err != nil {
		return nil, err
	}
	if before.ID == uuid.Nil {
		return nil, nil
	}
	risks, err := stats.ScanRisks(db, []uuid.UUID{before.ID})
	if err != nil {
		return nil, err
	}
	if value, ok := risks[before.ID]; ok {
		return &value, nil
	}
	return nil, nil
}

// Recorder to Record w kształcie, którego oczekuje zapis wyników: błąd
// trafia do logu, bo wyniki są już zapisane.
func Recorder(db *gorm.DB) func(ctx context.Context, ids []uuid.UUID) {
	return func(ctx context.Context, ids []uuid.UUID) {
		if err := Record(ctx, db, ids); err != nil {
			log.Printf("Powiadomienia: nie udało się zapisać dla %d skanów: %v", len(ids), err)
		}
	}
}
