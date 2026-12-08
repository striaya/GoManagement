package controllers

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type CreateCommentRequest struct {
	Content string `json:"content" binding:"required"`
}

type UpdateCommentRequest struct {
	Content string `json:"content" binding:"required"`
}

type CommentResponse struct {
	ID        uint      `json:"id"`
	TaskID    uint      `json:"task_id"`
	UserID    uint      `json:"user_id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      struct {
		ID     uint   `json:"id"`
		Name   string `json:"name"`
		Avatar string `json:"avatar"`
	} `json:"user"`
}

func loadCommentContext(c *gin.Context) (models.Project, models.Task, uint, bool) {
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

func commentQuery() *gorm.DB {
	return database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "avatar")
	})
}

func commentResponse(comment models.Comment) CommentResponse {
	var response CommentResponse
	response.ID = comment.ID
	response.TaskID = comment.TaskID
	response.UserID = comment.UserID
	response.Content = comment.Content
	response.CreatedAt = comment.CreatedAt
	response.UpdatedAt = comment.UpdatedAt
	response.User.ID = comment.User.ID
	response.User.Name = comment.User.Name
	response.User.Avatar = comment.User.Avatar
	return response
}

func canManageComment(project models.Project, comment models.Comment, actorID uint) bool {
	if project.OwnerID == actorID || comment.UserID == actorID {
		return true
	}
	var member models.ProjectMember
	err := database.DB.Where("project_id = ? AND user_id = ? AND role = ?", project.ID, actorID, "admin").First(&member).Error
	return err == nil
}

func CreateComment(c *gin.Context) {
	project, task, actorID, ok := loadCommentContext(c)
	if !ok {
		return
	}

	var req CreateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Isi komentar wajib diisi", "error": errorString(err)})
		return
	}

	comment := models.Comment{TaskID: task.ID, UserID: actorID, Content: strings.TrimSpace(req.Content)}
	if err := database.DB.Create(&comment).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal membuat komentar", "error": err.Error()})
		return
	}
	taskID := task.ID
	recordActivity(actorID, project.ID, &taskID, "comment.created", "Menambahkan komentar pada task: "+task.Title)
	if err := commentQuery().First(&comment, comment.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Komentar dibuat, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Komentar berhasil dibuat", "comment": commentResponse(comment)})
}

func GetComments(c *gin.Context) {
	_, task, _, ok := loadCommentContext(c)
	if !ok {
		return
	}

	var comments []models.Comment
	if err := commentQuery().Where("task_id = ?", task.ID).Order("created_at ASC").Find(&comments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil komentar"})
		return
	}
	response := make([]CommentResponse, 0, len(comments))
	for _, comment := range comments {
		response = append(response, commentResponse(comment))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Komentar berhasil diambil", "comments": response})
}

func GetComment(c *gin.Context) {
	_, task, _, ok := loadCommentContext(c)
	if !ok {
		return
	}

	var comment models.Comment
	if err := commentQuery().Where("task_id = ? AND id = ?", task.ID, c.Param("commentId")).First(&comment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Komentar tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Komentar berhasil ditemukan", "comment": commentResponse(comment)})
}

func UpdateComment(c *gin.Context) {
	project, task, actorID, ok := loadCommentContext(c)
	if !ok {
		return
	}

	var comment models.Comment
	if err := database.DB.Where("task_id = ? AND id = ?", task.ID, c.Param("commentId")).First(&comment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Komentar tidak ditemukan"})
		return
	}
	if !canManageComment(project, comment, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk mengubah komentar ini"})
		return
	}

	var req UpdateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Isi komentar wajib diisi", "error": errorString(err)})
		return
	}
	comment.Content = strings.TrimSpace(req.Content)
	if err := database.DB.Save(&comment).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memperbarui komentar"})
		return
	}
	taskID := task.ID
	recordActivity(actorID, project.ID, &taskID, "comment.updated", "Mengubah komentar pada task: "+task.Title)
	if err := commentQuery().First(&comment, comment.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Komentar diperbarui, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Komentar berhasil diperbarui", "comment": commentResponse(comment)})
}

func DeleteComment(c *gin.Context) {
	project, task, actorID, ok := loadCommentContext(c)
	if !ok {
		return
	}

	var comment models.Comment
	if err := database.DB.Where("task_id = ? AND id = ?", task.ID, c.Param("commentId")).First(&comment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Komentar tidak ditemukan"})
		return
	}
	if !canManageComment(project, comment, actorID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk menghapus komentar ini"})
		return
	}
	if err := database.DB.Delete(&comment).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus komentar"})
		return
	}
	taskID := task.ID
	recordActivity(actorID, project.ID, &taskID, "comment.deleted", "Menghapus komentar dari task: "+task.Title)
	c.JSON(http.StatusOK, gin.H{"message": "Komentar berhasil dihapus"})
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
