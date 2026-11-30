package results

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/prawo-i-piesc/backend/internal/models"
	"gorm.io/gorm"
)

// staleBatch to najwięcej skanów zamykanych w jednym obiegu; reszta czeka na
// następny.
const staleBatch = 200

// CloseStale zamyka jako FAILED skany, które czekają albo trwają dłużej, niż
// pozwala timeout: liczy się czas od startu, a gdy skan nie ruszył, od
// zlecenia. Tak kończą skany, do których nie dotarła wiadomość końcowa, np. po
// awarii demona albo silnika.
//
// Każdy skan zamyka jeden warunkowy UPDATE, więc przy kilku replikach zamyka
// go tylko jedna; zwraca ID skanów zamkniętych przez to wywołanie.
func (s *Store) CloseStale(ctx context.Context, timeout time.Duration, now time.Time) ([]uuid.UUID, error) {
	cutoff := now.Add(-timeout)
	open := []string{models.ScanStatusPending, models.ScanStatusRunning}
	stale := "status IN ? AND COALESCE(started_at, created_at) < ?"

	var closed []uuid.UUID
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		closed = nil
		for _, model := range []any{&models.Scan{}, &models.PremiumScan{}} {
			var candidates []uuid.UUID
			if err := tx.Model(model).Where(stale, open, cutoff).Limit(staleBatch).Pluck("id", &candidates).Error; err != nil {
				return err
			}
			for _, id := range candidates {
				res := tx.Model(model).
					Where("id = ? AND "+stale, id, open, cutoff).
					Updates(map[string]any{"status": models.ScanStatusFailed, "completed_at": &now})
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected == 1 {
					closed = append(closed, id)
				}
			}
		}
		return s.changed(tx, closed)
	})
	if err != nil {
		return nil, err
	}
	s.ended(ctx, closed)
	return closed, nil
}

// StaleScans co chwilę zamyka zawieszone skany.
type StaleScans struct {
	store   *Store
	timeout time.Duration
	now     func() time.Time
}

func NewStaleScans(store *Store, timeout time.Duration) *StaleScans {
	return &StaleScans{store: store, timeout: timeout, now: time.Now}
}

// Run zamyka zawieszone skany od razu, a potem co every, aż do końca ctx.
func (j *StaleScans) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		closed, err := j.store.CloseStale(ctx, j.timeout, j.now())
		if err != nil {
			log.Printf("results: nie udało się zamknąć zawieszonych skanów: %v", err)
		} else if len(closed) > 0 {
			log.Printf("results: %d skanów bez wiadomości końcowej przez %s oznaczono jako FAILED", len(closed), j.timeout)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
