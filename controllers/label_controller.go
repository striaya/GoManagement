package controllers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type LabelRequest struct {
	Name  string `json:"name" binding:"required"`
	Color string `json:"color"`
}

type AddTaskLabelRequest struct {
	LabelID uint `json:"label_id" binding:"required"`
}

type LabelResponse struct {
	ID        uint   `json:"id"`
	ProjectID uint   `json:"project_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
}

func labelResponse(label models.Label) LabelResponse {
	return LabelResponse{ID: label.ID, ProjectID: label.ProjectID, Name: label.Name, Color: label.Color}
}

func loadLabelProject(c *gin.Context) (models.Project, uint, bool) {
	project, userID, ok := loadTaskProject(c)
	return project, userID, ok
}

func canManageLabels(project models.Project, userID uint) bool {
	if project.OwnerID == userID {
		return true
	}
	var member models.ProjectMember
	err := database.DB.Where("project_id = ? AND user_id = ? AND role = ?", project.ID, userID, "admin").First(&member).Error
	return err == nil
}

func loadProjectLabel(c *gin.Context, projectID uint) (models.Label, bool) {
	var label models.Label
	if err := database.DB.Where("project_id = ? AND id = ?", projectID, c.Param("labelId")).First(&label).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Label tidak ditemukan"})
		return models.Label{}, false
	}
	return label, true
}

func CreateLabel(c *gin.Context) {
	project, userID, ok := loadLabelProject(c)
	if !ok {
		return
	}
	if !canManageLabels(project, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik atau admin project yang dapat mengelola label"})
		return
	}

	var req LabelRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Nama label wajib diisi", "error": errorString(err)})
		return
	}
	name := strings.TrimSpace(req.Name)
	var count int64
	if err := database.DB.Model(&models.Label{}).Where("project_id = ? AND name = ?", project.ID, name).Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa nama label"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"message": "Nama label sudah digunakan di project ini"})
		return
	}

	label := models.Label{ProjectID: project.ID, Name: name, Color: req.Color}
	if err := database.DB.Create(&label).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal membuat label", "error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Label berhasil dibuat", "label": labelResponse(label)})
}

func GetLabels(c *gin.Context) {
	project, _, ok := loadLabelProject(c)
	if !ok {
		return
	}
	var labels []models.Label
	if err := database.DB.Where("project_id = ?", project.ID).Order("name ASC").Find(&labels).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil label"})
		return
	}
	response := make([]LabelResponse, 0, len(labels))
	for _, label := range labels {
		response = append(response, labelResponse(label))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Label berhasil diambil", "labels": response})
}

func GetLabel(c *gin.Context) {
	project, _, ok := loadLabelProject(c)
	if !ok {
		return
	}
	label, ok := loadProjectLabel(c, project.ID)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Label berhasil ditemukan", "label": labelResponse(label)})
}

func UpdateLabel(c *gin.Context) {
	project, userID, ok := loadLabelProject(c)
	if !ok {
		return
	}
	if !canManageLabels(project, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik atau admin project yang dapat mengelola label"})
		return
	}
	label, ok := loadProjectLabel(c, project.ID)
	if !ok {
		return
	}
	var req LabelRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Nama label wajib diisi", "error": errorString(err)})
		return
	}
	name := strings.TrimSpace(req.Name)
	var count int64
	if err := database.DB.Model(&models.Label{}).Where("project_id = ? AND name = ? AND id <> ?", project.ID, name, label.ID).Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa nama label"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"message": "Nama label sudah digunakan di project ini"})
		return
	}
	label.Name = name
	label.Color = req.Color
	if err := database.DB.Save(&label).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui label"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Label berhasil diperbarui", "label": labelResponse(label)})
}

func DeleteLabel(c *gin.Context) {
	project, userID, ok := loadLabelProject(c)
	if !ok {
		return
	}
	if !canManageLabels(project, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik atau admin project yang dapat mengelola label"})
		return
	}
	label, ok := loadProjectLabel(c, project.ID)
	if !ok {
		return
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("label_id = ?", label.ID).Delete(&models.TaskLabel{}).Error; err != nil {
			return err
		}
		return tx.Delete(&label).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus label", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Label berhasil dihapus"})
}

func loadTaskForLabels(c *gin.Context) (models.Project, models.Task, uint, bool) {
	project, userID, ok := loadLabelProject(c)
	if !ok {
		return models.Project{}, models.Task{}, 0, false
	}
	var task models.Task
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("taskId")).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Task tidak ditemukan"})
		return models.Project{}, models.Task{}, 0, false
	}
	return project, task, userID, true
}

func AddTaskLabel(c *gin.Context) {
	project, task, _, ok := loadTaskForLabels(c)
	if !ok {
		return
	}
	var req AddTaskLabelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "label_id wajib diisi", "error": err.Error()})
		return
	}
	var label models.Label
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, req.LabelID).First(&label).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Label tidak ditemukan di project ini"})
		return
	}
	var existing models.TaskLabel
	err := database.DB.Where("task_id = ? AND label_id = ?", task.ID, label.ID).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "Label sudah terpasang pada task ini"})
		return
	}
	if err != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa label task"})
		return
	}
	link := models.TaskLabel{TaskID: task.ID, LabelID: label.ID}
	if err := database.DB.Create(&link).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memasang label ke task"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Label berhasil dipasang ke task", "label": labelResponse(label)})
}

func GetTaskLabels(c *gin.Context) {
	_, task, _, ok := loadTaskForLabels(c)
	if !ok {
		return
	}
	var links []models.TaskLabel
	if err := database.DB.Preload("Label").Where("task_id = ?", task.ID).Order("id ASC").Find(&links).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil label task"})
		return
	}
	response := make([]LabelResponse, 0, len(links))
	for _, link := range links {
		response = append(response, labelResponse(link.Label))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Label task berhasil diambil", "labels": response})
}

func RemoveTaskLabel(c *gin.Context) {
	_, task, _, ok := loadTaskForLabels(c)
	if !ok {
		return
	}
	result := database.DB.Where("task_id = ? AND label_id = ?", task.ID, c.Param("labelId")).Delete(&models.TaskLabel{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal melepas label dari task"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "Label tidak terpasang pada task ini"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Label berhasil dilepas dari task"})
}
