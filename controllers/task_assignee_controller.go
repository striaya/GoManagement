package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type AddTaskAssigneeRequest struct {
	UserID uint `json:"user_id" binding:"required"`
}

type TaskAssigneeResponse struct {
	ID        uint             `json:"id"`
	TaskID    uint             `json:"task_id"`
	UserID    uint             `json:"user_id"`
	CreatedAt string           `json:"created_at"`
	User      TaskAssigneeUser `json:"user"`
}

type TaskAssigneeUser struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
}

func loadTaskAssigneeContext(c *gin.Context) (models.Project, models.Task, uint, bool) {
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

func canManageTaskAssignees(project models.Project, task models.Task, actorID uint) bool {
	if project.OwnerID == actorID || task.CreatedByID == actorID {
		return true
	}

	var member models.ProjectMember
	err := database.DB.Where("project_id = ? AND user_id = ? AND role = ?", project.ID, actorID, "admin").First(&member).Error
	return err == nil
}

func taskAssigneeResponse(assignee models.TaskAssignee) TaskAssigneeResponse {
	return TaskAssigneeResponse{
		ID:        assignee.ID,
		TaskID:    assignee.TaskID,
		UserID:    assignee.UserID,
		CreatedAt: assignee.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		User: TaskAssigneeUser{
			ID:     assignee.User.ID,
			Name:   assignee.User.Name,
			Email:  assignee.User.Email,
			Avatar: assignee.User.Avatar,
		},
	}
}

func taskAssigneeQuery() *gorm.DB {
	return database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email", "avatar")
	})
}

func AddTaskAssignee(c *gin.Context) {
	project, task, actorID, ok := loadTaskAssigneeContext(c)
	if !ok {
		return
	}
	if !canManageTaskAssignees(project, task, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik project, pembuat task, atau admin project yang dapat mengatur assignee"})
		return
	}

	var req AddTaskAssigneeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data assignee tidak valid", "error": err.Error()})
		return
	}
	if req.UserID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "user_id wajib diisi"})
		return
	}
	if req.UserID != project.OwnerID {
		var projectMember models.ProjectMember
		if err := database.DB.Where("project_id = ? AND user_id = ?", project.ID, req.UserID).First(&projectMember).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "User harus menjadi member project terlebih dahulu"})
			return
		}
	}

	var existing models.TaskAssignee
	err := database.DB.Where("task_id = ? AND user_id = ?", task.ID, req.UserID).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "User sudah ditugaskan ke task ini"})
		return
	}
	if err != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa assignee task"})
		return
	}

	assignee := models.TaskAssignee{TaskID: task.ID, UserID: req.UserID}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&assignee).Error; err != nil {
			return err
		}
		notification := models.Notification{
			UserID:  req.UserID,
			Title:   "Kamu mendapat tugas baru",
			Message: "Kamu ditugaskan ke task: " + task.Title,
			Type:    "task_assigned",
		}
		return tx.Create(&notification).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menambahkan assignee atau membuat notifikasi", "error": err.Error()})
		return
	}
	taskID := task.ID
	recordActivity(actorID, project.ID, &taskID, "task.assignee_added", "Menugaskan user ke task: "+task.Title)
	if err := taskAssigneeQuery().First(&assignee, assignee.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Assignee ditambahkan, tetapi gagal mengambil datanya"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Assignee task berhasil ditambahkan", "assignee": taskAssigneeResponse(assignee)})
}

func GetTaskAssignees(c *gin.Context) {
	_, task, _, ok := loadTaskAssigneeContext(c)
	if !ok {
		return
	}

	var assignees []models.TaskAssignee
	if err := taskAssigneeQuery().Where("task_id = ?", task.ID).Order("id ASC").Find(&assignees).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil assignee task"})
		return
	}

	response := make([]TaskAssigneeResponse, 0, len(assignees))
	for _, assignee := range assignees {
		response = append(response, taskAssigneeResponse(assignee))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Assignee task berhasil diambil", "assignees": response})
}

func DeleteTaskAssignee(c *gin.Context) {
	project, task, actorID, ok := loadTaskAssigneeContext(c)
	if !ok {
		return
	}
	if !canManageTaskAssignees(project, task, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik project, pembuat task, atau admin project yang dapat mengatur assignee"})
		return
	}

	var assignee models.TaskAssignee
	if err := database.DB.Where("task_id = ? AND id = ?", task.ID, c.Param("assigneeId")).First(&assignee).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Assignee task tidak ditemukan"})
		return
	}
	if err := database.DB.Delete(&assignee).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus assignee task"})
		return
	}
	taskID := task.ID
	recordActivity(actorID, project.ID, &taskID, "task.assignee_removed", "Melepas user dari task: "+task.Title)
	c.JSON(http.StatusOK, gin.H{"message": "Assignee task berhasil dihapus"})
}
