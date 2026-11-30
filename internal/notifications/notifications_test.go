package notifications

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/prawo-i-piesc/backend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.PremiumScan{}, &models.ScanResult{}, &models.Notification{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func seedUser(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if err := db.Create(&models.User{ID: id, Email: id.String() + "@example.com", Role: models.UserRoleUser, CreatedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// scan zakłada skan premium; failed to wagi nieudanych testów.
func scan(t *testing.T, db *gorm.DB, owner uuid.UUID, status string, at time.Time, schedule *uuid.UUID, failed ...string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	completed := at.Add(time.Minute)
	if err := db.Create(&models.PremiumScan{ID: id, UserID: owner, TargetURL: "https://shop.example", Status: status, CreatedAt: at, CompletedAt: &completed, ScheduleID: schedule}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ScanResult{ScanID: id, TestName: "HTTPS Protocol Verification", Severity: "None", Passed: true}).Error; err != nil {
		t.Fatal(err)
	}
	for i, severity := range failed {
		if err := db.Create(&models.ScanResult{ScanID: id, TestName: "test-" + string(rune('a'+i)), Severity: severity, Passed: false}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func notes(t *testing.T, db *gorm.DB) []models.Notification {
	t.Helper()
	var all []models.Notification
	if err := db.Order("created_at").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	return all
}

func TestRecordScheduledScanAlwaysNotifiesOnce(t *testing.T) {
	db := testDB(t)
	owner := seedUser(t, db)
	schedule := uuid.New()
	now := time.Now()
	id := scan(t, db, owner, models.ScanStatusCompleted, now, &schedule, "LOW")

	for range 2 { // ponowione dostarczenie wiadomości końcowej
		if err := Record(context.Background(), db, []uuid.UUID{id}); err != nil {
			t.Fatal(err)
		}
	}
	all := notes(t, db)
	if len(all) != 1 {
		t.Fatalf("got %d notifications, want 1", len(all))
	}
	n := all[0]
	if n.UserID != owner || n.ScheduleID == nil || n.ScanStatus != models.ScanStatusCompleted || n.Risk == nil || *n.Risk != 5 || n.PreviousRisk != nil {
		t.Errorf("notification = %+v", n)
	}
}

func TestRecordManualScanNotifiesOnlyWhenRiskRose(t *testing.T) {
	db := testDB(t)
	owner := seedUser(t, db)
	start := time.Now().Add(-3 * time.Hour)
	scan(t, db, owner, models.ScanStatusCompleted, start, nil, "MEDIUM")                         // 25
	same := scan(t, db, owner, models.ScanStatusCompleted, start.Add(time.Hour), nil, "MEDIUM")  // 25
	worse := scan(t, db, owner, models.ScanStatusCompleted, start.Add(2*time.Hour), nil, "HIGH") // 50

	if err := Record(context.Background(), db, []uuid.UUID{same, worse}); err != nil {
		t.Fatal(err)
	}
	all := notes(t, db)
	if len(all) != 1 || all[0].ScanID != worse {
		t.Fatalf("notifications = %+v, want one for the worse scan", all)
	}
	if all[0].PreviousRisk == nil || *all[0].PreviousRisk != 25 || *all[0].Risk != 50 {
		t.Errorf("risk %v from %v, want 50 from 25", all[0].Risk, all[0].PreviousRisk)
	}
}

func TestRecordFailedScheduledScanHasNoRisk(t *testing.T) {
	db := testDB(t)
	owner := seedUser(t, db)
	schedule := uuid.New()
	id := scan(t, db, owner, models.ScanStatusFailed, time.Now(), &schedule, "HIGH")

	if err := Record(context.Background(), db, []uuid.UUID{id}); err != nil {
		t.Fatal(err)
	}
	all := notes(t, db)
	if len(all) != 1 || all[0].ScanStatus != models.ScanStatusFailed || all[0].Risk != nil {
		t.Fatalf("notifications = %+v, want one FAILED without risk", all)
	}
}

func TestRecordIgnoresRunningAndUnknownScans(t *testing.T) {
	db := testDB(t)
	owner := seedUser(t, db)
	schedule := uuid.New()
	running := scan(t, db, owner, models.ScanStatusRunning, time.Now(), &schedule)

	if err := Record(context.Background(), db, []uuid.UUID{running, uuid.New()}); err != nil {
		t.Fatal(err)
	}
	if all := notes(t, db); len(all) != 0 {
		t.Fatalf("notifications = %+v, want none", all)
	}
}
