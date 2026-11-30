package handlers

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prawo-i-piesc/backend/internal/favicons"
	"github.com/prawo-i-piesc/backend/internal/httpx"
	"github.com/prawo-i-piesc/backend/internal/models"
	"gorm.io/gorm"
)

// notificationsLimit to tyle najnowszych powiadomień, ile pokazuje dzwonek.
const notificationsLimit = 20

// markReadMax to najwięcej ID w jednym oznaczeniu jako przeczytane.
const markReadMax = 100

// NotificationHandler obsługuje powiadomienia konta w dzwonku.
type NotificationHandler struct {
	db    *gorm.DB
	icons *favicons.Service
}

func NewNotificationHandler(db *gorm.DB) *NotificationHandler {
	return &NotificationHandler{db: db}
}

// UseIcons włącza ikony witryn przy powiadomieniach.
func (h *NotificationHandler) UseIcons(icons *favicons.Service) {
	h.icons = icons
}

// HandleList zwraca najnowsze powiadomienia konta i liczbę nieprzeczytanych.
func (h *NotificationHandler) HandleList(c *gin.Context) {
	userID, ok := currentUserUUID(c)
	if !ok {
		return
	}

	var list []models.Notification
	if err := h.db.Where("user_id = ?", userID).
		Order("created_at DESC").
		Limit(notificationsLimit).
		Find(&list).Error; err != nil {
		log.Printf("Powiadomienia: nie udało się odczytać konta %s: %v", userID, err)
		httpx.Fail(c, httpx.CodeInternal)
		return
	}
	var unread int64
	if err := h.db.Model(&models.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Count(&unread).Error; err != nil {
		log.Printf("Powiadomienia: nie udało się policzyć nieprzeczytanych konta %s: %v", userID, err)
		httpx.Fail(c, httpx.CodeInternal)
		return
	}

	targets := make([]string, len(list))
	for i := range list {
		targets[i] = list[i].TargetURL
	}
	icons := h.icons.Lookup(c.Request.Context(), targets...)
	for i := range list {
		list[i].Favicon = icons.For(list[i].TargetURL)
	}
	if list == nil {
		list = []models.Notification{}
	}
	c.JSON(http.StatusOK, gin.H{"notifications": list, "unread": unread})
}

type markReadRequest struct {
	// IDs to powiadomienia do oznaczenia; puste znaczy: wszystkie.
	IDs []string `json:"ids"`
}

// HandleMarkRead oznacza powiadomienia konta jako przeczytane: podane albo,
// bez listy, wszystkie. Cudze ID nic nie zmieniają.
func (h *NotificationHandler) HandleMarkRead(c *gin.Context) {
	userID, ok := currentUserUUID(c)
	if !ok {
		return
	}

	var req markReadRequest
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			httpx.FailValidation(c, err)
			return
		}
	}
	if len(req.IDs) > markReadMax {
		httpx.FailWithFields(c, httpx.CodeValidationFailed, map[string]string{"ids": "max"})
		return
	}
	ids := make([]uuid.UUID, 0, len(req.IDs))
	for _, raw := range req.IDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.FailWithFields(c, httpx.CodeValidationFailed, map[string]string{"ids": "invalid"})
			return
		}
		ids = append(ids, id)
	}

	query := h.db.Model(&models.Notification{}).Where("user_id = ? AND read_at IS NULL", userID)
	if len(ids) > 0 {
		query = query.Where("id IN ?", ids)
	}
	if err := query.Update("read_at", time.Now()).Error; err != nil {
		log.Printf("Powiadomienia: nie udało się oznaczyć konta %s: %v", userID, err)
		httpx.Fail(c, httpx.CodeInternal)
		return
	}

	var unread int64
	if err := h.db.Model(&models.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Count(&unread).Error; err != nil {
		log.Printf("Powiadomienia: nie udało się policzyć nieprzeczytanych konta %s: %v", userID, err)
		httpx.Fail(c, httpx.CodeInternal)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unread": unread})
}
