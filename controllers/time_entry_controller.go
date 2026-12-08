package controllers

import (
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type StartTimeEntryRequest struct {
	Note string `json:"note"`
}

type UpdateTimeEntryRequest struct {
	StartedAt time.Time  `json:"started_at" binding:"required"`
	EndedAt   *time.Time `json:"ended_at"`
	Note      string     `json:"note"`
}

type TimeEntryResponse struct {
	ID        uint       `json:"id"`
	TaskID    uint       `json:"task_id"`
	UserID    uint       `json:"user_id"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
	Duration  int        `json:"duration_seconds"`
	Note      string     `json:"note"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	User      struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"user"`
}

func loadTimeEntryContext(c *gin.Context) (models.Project, models.Task, uint, bool) {
	project, actorID, ok := loadTaskProject(c)
	if !ok {
		return models.Project{}, models.Task{}, 0, false
	}
	var task models.Task
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("taskId")).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Task tidak ditemukan"})
		return models.Project{}, models.Task{}, 0, false
	}
	return project, task, actorID, true
}

func timeEntryQuery() *gorm.DB {
	return database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name")
	})
}

func timeEntryResponse(entry models.TimeEntry) TimeEntryResponse {
	var response TimeEntryResponse
	response.ID = entry.ID
	response.TaskID = entry.TaskID
	response.UserID = entry.UserID
	response.StartedAt = entry.StartedAt
	response.EndedAt = entry.EndedAt
	response.Duration = entry.Duration
	response.Note = entry.Note
	response.CreatedAt = entry.CreatedAt
	response.UpdatedAt = entry.UpdatedAt
	response.User.ID = entry.User.ID
	response.User.Name = entry.User.Name
	return response
}

func loadTimeEntry(c *gin.Context, task models.Task) (models.TimeEntry, bool) {
	var entry models.TimeEntry
	if err := database.DB.Where("task_id = ? AND id = ?", task.ID, c.Param("entryId")).First(&entry).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Time entry tidak ditemukan"})
		return models.TimeEntry{}, false
	}
	return entry, true
}

func canManageTimeEntry(project models.Project, entry models.TimeEntry, actorID uint) bool {
	if entry.UserID == actorID || project.OwnerID == actorID {
		return true
	}
	var member models.ProjectMember
	err := database.DB.Where("project_id = ? AND user_id = ? AND role = ?", project.ID, actorID, "admin").First(&member).Error
	return err == nil
}

func StartTimeEntry(c *gin.Context) {
	_, task, actorID, ok := loadTimeEntryContext(c)
	if !ok {
		return
	}
	var req StartTimeEntryRequest
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data time entry tidak valid", "error": err.Error()})
		return
	}

	var running models.TimeEntry
	err := database.DB.Where("task_id = ? AND user_id = ? AND ended_at IS NULL", task.ID, actorID).First(&running).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "Kamu sudah memiliki timer aktif untuk task ini"})
		return
	}
	if err != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa timer aktif"})
		return
	}

	entry := models.TimeEntry{TaskID: task.ID, UserID: actorID, StartedAt: time.Now().UTC(), Note: req.Note}
	if err := database.DB.Create(&entry).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memulai timer", "error": err.Error()})
		return
	}
	if err := timeEntryQuery().First(&entry, entry.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Timer dimulai, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Timer berhasil dimulai", "time_entry": timeEntryResponse(entry)})
}

func GetTimeEntries(c *gin.Context) {
	_, task, _, ok := loadTimeEntryContext(c)
	if !ok {
		return
	}
	var entries []models.TimeEntry
	if err := timeEntryQuery().Where("task_id = ?", task.ID).Order("started_at DESC").Find(&entries).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil time entry"})
		return
	}
	response := make([]TimeEntryResponse, 0, len(entries))
	for _, entry := range entries {
		response = append(response, timeEntryResponse(entry))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Time entry berhasil diambil", "time_entries": response})
}

func GetTimeEntry(c *gin.Context) {
	_, task, _, ok := loadTimeEntryContext(c)
	if !ok {
		return
	}
	entry, ok := loadTimeEntry(c, task)
	if !ok {
		return
	}
	if err := timeEntryQuery().First(&entry, entry.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil time entry"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Time entry berhasil ditemukan", "time_entry": timeEntryResponse(entry)})
}

func StopTimeEntry(c *gin.Context) {
	project, task, actorID, ok := loadTimeEntryContext(c)
	if !ok {
		return
	}
	entry, ok := loadTimeEntry(c, task)
	if !ok {
		return
	}
	if !canManageTimeEntry(project, entry, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk menghentikan timer ini"})
		return
	}
	if entry.EndedAt != nil {
		c.JSON(http.StatusConflict, gin.H{"message": "Timer ini sudah dihentikan"})
		return
	}
	endedAt := time.Now().UTC()
	entry.EndedAt = &endedAt
	entry.Duration = int(endedAt.Sub(entry.StartedAt).Seconds())
	if err := database.DB.Save(&entry).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghentikan timer"})
		return
	}
	if err := timeEntryQuery().First(&entry, entry.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Timer dihentikan, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Timer berhasil dihentikan", "time_entry": timeEntryResponse(entry)})
}

func UpdateTimeEntry(c *gin.Context) {
	project, task, actorID, ok := loadTimeEntryContext(c)
	if !ok {
		return
	}
	entry, ok := loadTimeEntry(c, task)
	if !ok {
		return
	}
	if !canManageTimeEntry(project, entry, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk mengubah time entry ini"})
		return
	}
	var req UpdateTimeEntryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data time entry tidak valid", "error": err.Error()})
		return
	}
	if req.EndedAt != nil && !req.EndedAt.After(req.StartedAt) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "ended_at harus setelah started_at"})
		return
	}
	entry.StartedAt = req.StartedAt
	entry.EndedAt = req.EndedAt
	entry.Note = req.Note
	entry.Duration = 0
	if entry.EndedAt != nil {
		entry.Duration = int(entry.EndedAt.Sub(entry.StartedAt).Seconds())
	}
	if err := database.DB.Save(&entry).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui time entry"})
		return
	}
	if err := timeEntryQuery().First(&entry, entry.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Time entry diperbarui, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Time entry berhasil diperbarui", "time_entry": timeEntryResponse(entry)})
}

func DeleteTimeEntry(c *gin.Context) {
	project, task, actorID, ok := loadTimeEntryContext(c)
	if !ok {
		return
	}
	entry, ok := loadTimeEntry(c, task)
	if !ok {
		return
	}
	if !canManageTimeEntry(project, entry, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk menghapus time entry ini"})
		return
	}
	if err := database.DB.Delete(&entry).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus time entry"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Time entry berhasil dihapus"})
}
