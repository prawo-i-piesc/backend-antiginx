package results

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prawo-i-piesc/backend/internal/models"
)

func TestCloseStaleFailsOnlyScansPastTheTimeout(t *testing.T) {
	db := testDB(t)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	old := now.Add(-time.Hour)
	recent := now.Add(-5 * time.Minute)

	stuckRunning := newID(t)
	stuckPending := newID(t)
	fresh := newID(t)
	done := newID(t)
	startedLate := newID(t)
	records := []any{
		&models.PremiumScan{ID: stuckRunning, UserID: newID(t), TargetURL: "https://a.example", Status: models.ScanStatusRunning, CreatedAt: old, StartedAt: &old},
		&models.Scan{ID: stuckPending, TargetURL: "https://b.example", Status: models.ScanStatusPending, CreatedAt: old},
		&models.Scan{ID: fresh, TargetURL: "https://c.example", Status: models.ScanStatusRunning, CreatedAt: recent, StartedAt: &recent},
		&models.Scan{ID: done, TargetURL: "https://d.example", Status: models.ScanStatusCompleted, CreatedAt: old, StartedAt: &old, CompletedAt: &old},
		// Długo czekał w kolejce, ale ruszył niedawno: liczy się start.
		&models.Scan{ID: startedLate, TargetURL: "https://e.example", Status: models.ScanStatusRunning, CreatedAt: old, StartedAt: &recent},
	}
	for _, r := range records {
		if err := db.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}

	var ended []uuid.UUID
	store := NewStore(db, nil).OnFinished(func(_ context.Context, ids []uuid.UUID) { ended = append(ended, ids...) })
	closed, err := store.CloseStale(context.Background(), 30*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(closed) != 2 || len(ended) != 2 {
		t.Fatalf("closed %v, finished hook got %v; want the two stuck scans", closed, ended)
	}

	var free models.Scan
	db.Take(&free, "id = ?", stuckPending)
	var premium models.PremiumScan
	db.Take(&premium, "id = ?", stuckRunning)
	for _, got := range []struct {
		status    string
		completed *time.Time
	}{{free.Status, free.CompletedAt}, {premium.Status, premium.CompletedAt}} {
		if got.status != models.ScanStatusFailed || got.completed == nil {
			t.Errorf("status %s, completed_at %v; want FAILED with completed_at", got.status, got.completed)
		}
	}
	for _, id := range []uuid.UUID{fresh, done, startedLate} {
		var s models.Scan
		db.Take(&s, "id = ?", id)
		if s.Status == models.ScanStatusFailed {
			t.Errorf("scan %s was closed, want it left alone", id)
		}
	}

	// Drugi obieg (albo druga replika) nie ma już czego zamknąć.
	again, err := store.CloseStale(context.Background(), 30*time.Minute, now)
	if err != nil || len(again) != 0 {
		t.Errorf("second CloseStale closed %v (err %v), want nothing", again, err)
	}
}
