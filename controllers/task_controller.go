package controllers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type CreateTaskRequest struct {
	Title       string     `json:"title" binding:"required"`
	Description string     `json:"description"`
	StatusID    uint       `json:"status_id" binding:"required"`
	PriorityID  uint       `json:"priority_id" binding:"required"`
	ParentID    *uint      `json:"parent_id"`
	DueDate     *time.Time `json:"due_date"`
}

type UpdateTaskRequest struct {
	Title       string     `json:"title" binding:"required"`
	Description string     `json:"description"`
	StatusID    uint       `json:"status_id" binding:"required"`
	PriorityID  uint       `json:"priority_id" binding:"required"`
	ParentID    *uint      `json:"parent_id"`
	DueDate     *time.Time `json:"due_date"`
}

type TaskResponse struct {
	ID          uint       `json:"id"`
	ProjectID   uint       `json:"project_id"`
	TaskNumber  int        `json:"task_number"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	StatusID    uint       `json:"status_id"`
	PriorityID  uint       `json:"priority_id"`
	CreatedByID uint       `json:"created_by_id"`
	ParentID    *uint      `json:"parent_id"`
	DueDate     *time.Time `json:"due_date"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Status      struct {
		ID       uint   `json:"id"`
		Name     string `json:"name"`
		Color    string `json:"color"`
		Position int    `json:"position"`
	} `json:"status"`
	Priority struct {
		ID    uint   `json:"id"`
		Name  string `json:"name"`
		Level int    `json:"level"`
	} `json:"priority"`
	CreatedBy struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"created_by"`
}

func taskActorID(c *gin.Context) (uint, bool) {
	claimsValue, exists := c.Get("claims")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "User tidak terautentikasi"})
		return 0, false
	}
	claims, ok := claimsValue.(jwt.MapClaims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Claims tidak valid"})
		return 0, false
	}
	userID, ok := claims["user_id"].(float64)
	if !ok || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "User ID tidak valid"})
		return 0, false
	}
	return uint(userID), true
}

func loadTaskProject(c *gin.Context) (models.Project, uint, bool) {
	userID, ok := taskActorID(c)
	if !ok {
		return models.Project{}, 0, false
	}

	var project models.Project
	if err := database.DB.First(&project, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Project tidak ditemukan"})
		return models.Project{}, 0, false
	}

	if project.OwnerID != userID {
		var member models.ProjectMember
		if err := database.DB.Where("project_id = ? AND user_id = ?", project.ID, userID).
			First(&member).Error; err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": "Kamu bukan member project ini"})
			return models.Project{}, 0, false
		}
	}

	return project, userID, true
}

func validateTaskReferences(projectID uint, statusID, priorityID uint, parentID *uint) error {
	var count int64
	if err := database.DB.Model(&models.Status{}).Where("id = ?", statusID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	if err := database.DB.Model(&models.Priority{}).Where("id = ?", priorityID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	if parentID != nil {
		if *parentID == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := database.DB.Model(&models.Task{}).
			Where("id = ? AND project_id = ?", *parentID, projectID).
			Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}

func taskResponse(task models.Task) TaskResponse {
	var response TaskResponse
	response.ID = task.ID
	response.ProjectID = task.ProjectID
	response.TaskNumber = task.TaskNumber
	response.Title = task.Title
	response.Description = task.Description
	response.StatusID = task.StatusID
	response.PriorityID = task.PriorityID
	response.CreatedByID = task.CreatedByID
	response.ParentID = task.ParentID
	response.DueDate = task.DueDate
	response.CreatedAt = task.CreatedAt
	response.UpdatedAt = task.UpdatedAt
	response.Status.ID = task.Status.ID
	response.Status.Name = task.Status.Name
	response.Status.Color = task.Status.Color
	response.Status.Position = task.Status.Position
	response.Priority.ID = task.Priority.ID
	response.Priority.Name = task.Priority.Name
	response.Priority.Level = task.Priority.Level
	response.CreatedBy.ID = task.CreatedBy.ID
	response.CreatedBy.Name = task.CreatedBy.Name
	return response
}

func taskQuery() *gorm.DB {
	return database.DB.
		Preload("Status").
		Preload("Priority").
		Preload("CreatedBy", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "name")
		})
}

func CreateTask(c *gin.Context) {
	project, userID, ok := loadTaskProject(c)
	if !ok {
		return
	}

	var req CreateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data task tidak valid", "error": err.Error()})
		return
	}
	if err := validateTaskReferences(project.ID, req.StatusID, req.PriorityID, req.ParentID); err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Status, priority, atau parent task tidak valid"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa data task"})
		return
	}

	var lastTaskNumber int
	if err := database.DB.Model(&models.Task{}).Where("project_id = ?", project.ID).
		Select("COALESCE(MAX(task_number), 0)").Scan(&lastTaskNumber).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menentukan nomor task"})
		return
	}

	task := models.Task{
		ProjectID:   project.ID,
		StatusID:    req.StatusID,
		PriorityID:  req.PriorityID,
		CreatedByID: userID,
		ParentID:    req.ParentID,
		Title:       req.Title,
		Description: req.Description,
		TaskNumber:  lastTaskNumber + 1,
		DueDate:     req.DueDate,
	}
	if err := database.DB.Create(&task).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal membuat task", "error": err.Error()})
		return
	}
	taskID := task.ID
	recordActivity(userID, project.ID, &taskID, "task.created", "Membuat task: "+task.Title)
	if err := taskQuery().First(&task, task.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Task dibuat, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Task berhasil dibuat", "task": taskResponse(task)})
}

func GetTasks(c *gin.Context) {
	project, _, ok := loadTaskProject(c)
	if !ok {
		return
	}

	var tasks []models.Task
	if err := taskQuery().Where("project_id = ?", project.ID).Order("task_number ASC").Find(&tasks).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil task"})
		return
	}
	response := make([]TaskResponse, 0, len(tasks))
	for _, task := range tasks {
		response = append(response, taskResponse(task))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Task berhasil diambil", "tasks": response})
}

func GetTask(c *gin.Context) {
	project, _, ok := loadTaskProject(c)
	if !ok {
		return
	}

	var task models.Task
	if err := taskQuery().Where("project_id = ? AND id = ?", project.ID, c.Param("taskId")).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Task tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Task berhasil ditemukan", "task": taskResponse(task)})
}

func UpdateTask(c *gin.Context) {
	project, userID, ok := loadTaskProject(c)
	if !ok {
		return
	}

	var task models.Task
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("taskId")).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Task tidak ditemukan"})
		return
	}

	var req UpdateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data task tidak valid", "error": err.Error()})
		return
	}
	if err := validateTaskReferences(project.ID, req.StatusID, req.PriorityID, req.ParentID); err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Status, priority, atau parent task tidak valid"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa data task"})
		return
	}
	if req.ParentID != nil && *req.ParentID == task.ID {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Task tidak bisa menjadi parent untuk dirinya sendiri"})
		return
	}

	task.Title = req.Title
	task.Description = req.Description
	task.StatusID = req.StatusID
	task.PriorityID = req.PriorityID
	task.ParentID = req.ParentID
	task.DueDate = req.DueDate
	if err := database.DB.Save(&task).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui task", "error": err.Error()})
		return
	}
	taskID := task.ID
	recordActivity(userID, project.ID, &taskID, "task.updated", "Memperbarui task: "+task.Title)
	if err := taskQuery().First(&task, task.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Task diperbarui, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Task berhasil diperbarui", "task": taskResponse(task)})
}

func DeleteTask(c *gin.Context) {
	project, userID, ok := loadTaskProject(c)
	if !ok {
		return
	}

	var task models.Task
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("taskId")).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Task tidak ditemukan"})
		return
	}
	if err := database.DB.Delete(&task).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus task", "error": err.Error()})
		return
	}
	taskID := task.ID
	recordActivity(userID, project.ID, &taskID, "task.deleted", "Menghapus task: "+task.Title)
	c.JSON(http.StatusOK, gin.H{"message": "Task berhasil dihapus"})
}
