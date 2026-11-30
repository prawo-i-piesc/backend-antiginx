package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prawo-i-piesc/backend/internal/models"
	"gorm.io/gorm"
)

func notificationRouter(db *gorm.DB, userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewNotificationHandler(db)
	r := gin.New()
	users := r.Group("/users", func(c *gin.Context) {
		c.Set("userID", userID.String())
		c.Next()
	})
	users.GET("/notifications", h.HandleList)
	users.POST("/notifications/read", h.HandleMarkRead)
	return r
}

func seedNotification(t *testing.T, db *gorm.DB, owner uuid.UUID, at time.Time, read bool) uuid.UUID {
	t.Helper()
	id := newID(t)
	risk := 25
	n := models.Notification{ID: id, UserID: owner, ScanID: newID(t), TargetURL: "https://shop.example", ScanStatus: models.ScanStatusCompleted, Risk: &risk, CreatedAt: at}
	if read {
		n.ReadAt = &at
	}
	if err := db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func TestNotificationsListOwnNewestFirstWithUnreadCount(t *testing.T) {
	db := testDB(t)
	now := time.Now()
	jan := seedUser(t, db, "jan@example.com", "Jan", models.UserRoleUser, now)
	ola := seedUser(t, db, "ola@example.com", "Ola", models.UserRoleUser, now)
	older := seedNotification(t, db, jan, now.Add(-time.Hour), true)
	newer := seedNotification(t, db, jan, now, false)
	seedNotification(t, db, ola, now, false)

	w := httptest.NewRecorder()
	notificationRouter(db, jan).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users/notifications", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	got := decode[struct {
		Notifications []models.Notification `json:"notifications"`
		Unread        int                   `json:"unread"`
	}](t, w.Body.Bytes())
	if len(got.Notifications) != 2 || got.Notifications[0].ID != newer || got.Notifications[1].ID != older {
		t.Fatalf("notifications = %+v, want Jan's two, newest first", got.Notifications)
	}
	if got.Unread != 1 {
		t.Errorf("unread = %d, want 1", got.Unread)
	}
}

func TestNotificationsMarkReadSomeOrAll(t *testing.T) {
	db := testDB(t)
	now := time.Now()
	jan := seedUser(t, db, "jan@example.com", "Jan", models.UserRoleUser, now)
	ola := seedUser(t, db, "ola@example.com", "Ola", models.UserRoleUser, now)
	first := seedNotification(t, db, jan, now.Add(-time.Minute), false)
	seedNotification(t, db, jan, now, false)
	olas := seedNotification(t, db, ola, now, false)
	r := notificationRouter(db, jan)

	post := func(body string) map[string]int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/users/notifications/read", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		return decode[map[string]int](t, w.Body.Bytes())
	}

	// Cudze ID nic nie zmienia.
	if got := post(`{"ids":["` + first.String() + `","` + olas.String() + `"]}`); got["unread"] != 1 {
		t.Errorf("after marking one, unread = %d, want 1", got["unread"])
	}
	var ola1 models.Notification
	db.Take(&ola1, "id = ?", olas)
	if ola1.ReadAt != nil {
		t.Error("someone else's notification was marked read")
	}
	if got := post(`{}`); got["unread"] != 0 {
		t.Errorf("after marking all, unread = %d, want 0", got["unread"])
	}
}

func TestNotificationsMarkReadRejectsBadIDs(t *testing.T) {
	db := testDB(t)
	jan := seedUser(t, db, "jan@example.com", "Jan", models.UserRoleUser, time.Now())
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/users/notifications/read", strings.NewReader(`{"ids":["nope"]}`))
	req.Header.Set("Content-Type", "application/json")
	notificationRouter(db, jan).ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", w.Code)
	}
}
