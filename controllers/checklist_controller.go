package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type CreateChecklistRequest struct {
	Title string `json:"title" binding:"required"`
}

type UpdateChecklistRequest struct {
	Title string `json:"title" binding:"required"`
}

type CreateChecklistItemRequest struct {
	Content  string `json:"content" binding:"required"`
	Position *int   `json:"position"`
}

type UpdateChecklistItemRequest struct {
	Content     *string `json:"content"`
	IsCompleted *bool   `json:"is_completed"`
	Position    *int    `json:"position"`
}

type ChecklistItemResponse struct {
	ID          uint   `json:"id"`
	ChecklistID uint   `json:"checklist_id"`
	Content     string `json:"content"`
	IsCompleted bool   `json:"is_completed"`
	Position    int    `json:"position"`
}

type ChecklistResponse struct {
	ID        uint                    `json:"id"`
	TaskID    uint                    `json:"task_id"`
	Title     string                  `json:"title"`
	CreatedAt string                  `json:"created_at"`
	UpdatedAt string                  `json:"updated_at"`
	Items     []ChecklistItemResponse `json:"items"`
}

func loadChecklistContext(c *gin.Context) (models.Task, bool) {
	project, _, ok := loadTaskProject(c)
	if !ok {
		return models.Task{}, false
	}

	var task models.Task
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("taskId")).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Task tidak ditemukan"})
		return models.Task{}, false
	}
	return task, true
}

func checklistQuery() *gorm.DB {
	return database.DB.Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("position ASC, id ASC")
	})
}

func checklistResponse(checklist models.Checklist) ChecklistResponse {
	response := ChecklistResponse{
		ID:        checklist.ID,
		TaskID:    checklist.TaskID,
		Title:     checklist.Title,
		CreatedAt: checklist.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: checklist.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		Items:     make([]ChecklistItemResponse, 0, len(checklist.Items)),
	}
	for _, item := range checklist.Items {
		response.Items = append(response.Items, ChecklistItemResponse{
			ID:          item.ID,
			ChecklistID: item.ChecklistID,
			Content:     item.Content,
			IsCompleted: item.IsCompleted,
			Position:    item.Position,
		})
	}
	return response
}

func loadChecklist(c *gin.Context, taskID uint) (models.Checklist, bool) {
	var checklist models.Checklist
	if err := database.DB.Where("task_id = ? AND id = ?", taskID, c.Param("checklistId")).First(&checklist).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Checklist tidak ditemukan"})
		return models.Checklist{}, false
	}
	return checklist, true
}

func CreateChecklist(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}

	var req CreateChecklistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data checklist tidak valid", "error": err.Error()})
		return
	}
	checklist := models.Checklist{TaskID: task.ID, Title: req.Title}
	if err := database.DB.Create(&checklist).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal membuat checklist", "error": err.Error()})
		return
	}
	checklist.Items = []models.ChecklistItem{}
	c.JSON(http.StatusCreated, gin.H{"message": "Checklist berhasil dibuat", "checklist": checklistResponse(checklist)})
}

func GetChecklists(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	var checklists []models.Checklist
	if err := checklistQuery().Where("task_id = ?", task.ID).Order("id ASC").Find(&checklists).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil checklist"})
		return
	}
	response := make([]ChecklistResponse, 0, len(checklists))
	for _, checklist := range checklists {
		response = append(response, checklistResponse(checklist))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Checklist berhasil diambil", "checklists": response})
}

func GetChecklist(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	checklist, ok := loadChecklist(c, task.ID)
	if !ok {
		return
	}
	if err := checklistQuery().First(&checklist, checklist.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil checklist"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Checklist berhasil ditemukan", "checklist": checklistResponse(checklist)})
}

func UpdateChecklist(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	checklist, ok := loadChecklist(c, task.ID)
	if !ok {
		return
	}
	var req UpdateChecklistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data checklist tidak valid", "error": err.Error()})
		return
	}
	checklist.Title = req.Title
	if err := database.DB.Save(&checklist).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui checklist"})
		return
	}
	if err := checklistQuery().First(&checklist, checklist.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Checklist diperbarui, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Checklist berhasil diperbarui", "checklist": checklistResponse(checklist)})
}

func DeleteChecklist(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	checklist, ok := loadChecklist(c, task.ID)
	if !ok {
		return
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("checklist_id = ?", checklist.ID).Delete(&models.ChecklistItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&checklist).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus checklist", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Checklist berhasil dihapus"})
}

func AddChecklistItem(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	checklist, ok := loadChecklist(c, task.ID)
	if !ok {
		return
	}
	var req CreateChecklistItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data item checklist tidak valid", "error": err.Error()})
		return
	}
	position := 0
	if req.Position != nil {
		position = *req.Position
	} else {
		var lastPosition int
		if err := database.DB.Model(&models.ChecklistItem{}).Where("checklist_id = ?", checklist.ID).
			Select("COALESCE(MAX(position), -1)").Scan(&lastPosition).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menentukan posisi item"})
			return
		}
		position = lastPosition + 1
	}
	item := models.ChecklistItem{ChecklistID: checklist.ID, Content: req.Content, Position: position}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menambahkan item checklist", "error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Item checklist berhasil ditambahkan", "item": item})
}

func UpdateChecklistItem(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	checklist, ok := loadChecklist(c, task.ID)
	if !ok {
		return
	}
	var item models.ChecklistItem
	if err := database.DB.Where("checklist_id = ? AND id = ?", checklist.ID, c.Param("itemId")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Item checklist tidak ditemukan"})
		return
	}
	var req UpdateChecklistItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data item checklist tidak valid", "error": err.Error()})
		return
	}
	if req.Content == nil && req.IsCompleted == nil && req.Position == nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Isi minimal satu field untuk diperbarui"})
		return
	}
	if req.Content != nil {
		item.Content = *req.Content
	}
	if req.IsCompleted != nil {
		item.IsCompleted = *req.IsCompleted
	}
	if req.Position != nil {
		item.Position = *req.Position
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui item checklist"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Item checklist berhasil diperbarui", "item": item})
}

func DeleteChecklistItem(c *gin.Context) {
	task, ok := loadChecklistContext(c)
	if !ok {
		return
	}
	checklist, ok := loadChecklist(c, task.ID)
	if !ok {
		return
	}
	var item models.ChecklistItem
	if err := database.DB.Where("checklist_id = ? AND id = ?", checklist.ID, c.Param("itemId")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Item checklist tidak ditemukan"})
		return
	}
	if err := database.DB.Delete(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus item checklist"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Item checklist berhasil dihapus"})
}
