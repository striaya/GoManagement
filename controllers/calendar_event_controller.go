package controllers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type CreateCalendarEventRequest struct {
	Title       string    `json:"title" binding:"required"`
	Description string    `json:"description"`
	StartAt     time.Time `json:"start_at" binding:"required"`
	EndAt       time.Time `json:"end_at" binding:"required"`
}

type UpdateCalendarEventRequest struct {
	Title       string    `json:"title" binding:"required"`
	Description string    `json:"description"`
	StartAt     time.Time `json:"start_at" binding:"required"`
	EndAt       time.Time `json:"end_at" binding:"required"`
}

type CalendarEventResponse struct {
	ID          uint      `json:"id"`
	WorkspaceID uint      `json:"workspace_id"`
	CreatedByID uint      `json:"created_by_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	StartAt     time.Time `json:"start_at"`
	EndAt       time.Time `json:"end_at"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedBy   struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"created_by"`
}

func calendarEventQuery() *gorm.DB {
	return database.DB.Preload("CreatedBy", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name")
	})
}

func calendarEventResponse(event models.CalendarEvent) CalendarEventResponse {
	var response CalendarEventResponse
	response.ID = event.ID
	response.WorkspaceID = event.WorkspaceID
	response.CreatedByID = event.CreatedByID
	response.Title = event.Title
	response.Description = event.Description
	response.StartAt = event.StartAt
	response.EndAt = event.EndAt
	response.CreatedAt = event.CreatedAt
	response.UpdatedAt = event.UpdatedAt
	response.CreatedBy.ID = event.CreatedBy.ID
	response.CreatedBy.Name = event.CreatedBy.Name
	return response
}

func loadCalendarEventContext(c *gin.Context) (models.Workspace, uint, models.WorkspaceMember, bool) {
	return loadWorkspaceMemberContext(c)
}

func loadCalendarEvent(c *gin.Context, workspaceID uint) (models.CalendarEvent, bool) {
	var event models.CalendarEvent
	if err := database.DB.Where("workspace_id = ? AND id = ?", workspaceID, c.Param("eventId")).First(&event).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Calendar event tidak ditemukan"})
		return models.CalendarEvent{}, false
	}
	return event, true
}

func canManageCalendarEvent(workspace models.Workspace, membership models.WorkspaceMember, event models.CalendarEvent, userID uint) bool {
	return event.CreatedByID == userID || canManageWorkspaceMembers(workspace, membership, userID)
}

func CreateCalendarEvent(c *gin.Context) {
	workspace, userID, _, ok := loadCalendarEventContext(c)
	if !ok {
		return
	}

	var req CreateCalendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data calendar event tidak valid", "error": err.Error()})
		return
	}
	if !req.EndAt.After(req.StartAt) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "end_at harus setelah start_at"})
		return
	}

	event := models.CalendarEvent{
		WorkspaceID: workspace.ID,
		CreatedByID: userID,
		Title:       req.Title,
		Description: req.Description,
		StartAt:     req.StartAt,
		EndAt:       req.EndAt,
	}
	if err := database.DB.Create(&event).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal membuat calendar event", "error": err.Error()})
		return
	}
	if err := calendarEventQuery().First(&event, event.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Event dibuat, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Calendar event berhasil dibuat", "event": calendarEventResponse(event)})
}

func GetCalendarEvents(c *gin.Context) {
	workspace, _, _, ok := loadCalendarEventContext(c)
	if !ok {
		return
	}
	var events []models.CalendarEvent
	if err := calendarEventQuery().Where("workspace_id = ?", workspace.ID).Order("start_at ASC").Find(&events).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil calendar event"})
		return
	}
	response := make([]CalendarEventResponse, 0, len(events))
	for _, event := range events {
		response = append(response, calendarEventResponse(event))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Calendar event berhasil diambil", "events": response})
}

func GetCalendarEvent(c *gin.Context) {
	workspace, _, _, ok := loadCalendarEventContext(c)
	if !ok {
		return
	}
	event, ok := loadCalendarEvent(c, workspace.ID)
	if !ok {
		return
	}
	if err := calendarEventQuery().First(&event, event.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil calendar event"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Calendar event berhasil ditemukan", "event": calendarEventResponse(event)})
}

func UpdateCalendarEvent(c *gin.Context) {
	workspace, userID, membership, ok := loadCalendarEventContext(c)
	if !ok {
		return
	}
	event, ok := loadCalendarEvent(c, workspace.ID)
	if !ok {
		return
	}
	if !canManageCalendarEvent(workspace, membership, event, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk mengubah event ini"})
		return
	}
	var req UpdateCalendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data calendar event tidak valid", "error": err.Error()})
		return
	}
	if !req.EndAt.After(req.StartAt) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "end_at harus setelah start_at"})
		return
	}
	event.Title = req.Title
	event.Description = req.Description
	event.StartAt = req.StartAt
	event.EndAt = req.EndAt
	if err := database.DB.Save(&event).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui calendar event"})
		return
	}
	if err := calendarEventQuery().First(&event, event.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Event diperbarui, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Calendar event berhasil diperbarui", "event": calendarEventResponse(event)})
}

func DeleteCalendarEvent(c *gin.Context) {
	workspace, userID, membership, ok := loadCalendarEventContext(c)
	if !ok {
		return
	}
	event, ok := loadCalendarEvent(c, workspace.ID)
	if !ok {
		return
	}
	if !canManageCalendarEvent(workspace, membership, event, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk menghapus event ini"})
		return
	}
	if err := database.DB.Delete(&event).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus calendar event"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Calendar event berhasil dihapus"})
}
