package controllers

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

const maxAttachmentSize = 20 << 20

type AttachmentResponse struct {
	ID        uint   `json:"id"`
	TaskID    uint   `json:"task_id"`
	UserID    uint   `json:"user_id"`
	FileName  string `json:"file_name"`
	FileType  string `json:"file_type"`
	FileSize  int64  `json:"file_size"`
	CreatedAt string `json:"created_at"`
	Download  string `json:"download_url"`
	User      struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"user"`
}

func attachmentResponse(attachment models.Attachment) AttachmentResponse {
	var response AttachmentResponse
	response.ID = attachment.ID
	response.TaskID = attachment.TaskID
	response.UserID = attachment.UserID
	response.FileName = attachment.FileName
	response.FileType = attachment.FileType
	response.FileSize = attachment.FileSize
	response.CreatedAt = attachment.CreatedAt.Format("2006-01-02T15:04:05Z07:00")
	response.Download = fmt.Sprintf("/api/projects/%d/tasks/%d/attachments/%d/download", attachment.Task.ProjectID, attachment.TaskID, attachment.ID)
	response.User.ID = attachment.User.ID
	response.User.Name = attachment.User.Name
	return response
}

func loadAttachmentContext(c *gin.Context) (models.Project, models.Task, uint, bool) {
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

func attachmentQuery() *gorm.DB {
	return database.DB.Preload("Task", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "project_id")
	}).Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name")
	})
}

func loadAttachment(c *gin.Context, task models.Task) (models.Attachment, bool) {
	var attachment models.Attachment
	if err := attachmentQuery().Where("task_id = ? AND id = ?", task.ID, c.Param("attachmentId")).First(&attachment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Attachment tidak ditemukan"})
		return models.Attachment{}, false
	}
	return attachment, true
}

func CreateAttachment(c *gin.Context) {
	_, task, actorID, ok := loadAttachmentContext(c)
	if !ok {
		return
	}

	// Leave room for multipart boundaries and headers while enforcing the
	// actual uploaded file size below.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAttachmentSize+(1<<20))
	header, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "File wajib diunggah dengan field bernama file", "error": err.Error()})
		return
	}
	if header.Size > maxAttachmentSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "Ukuran file maksimal 20 MB"})
		return
	}

	uploadDir := filepath.Join("uploads", "tasks", strconv.FormatUint(uint64(task.ID), 10))
	if err := os.MkdirAll(uploadDir, 0750); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menyiapkan penyimpanan file"})
		return
	}

	file, err := header.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "File tidak dapat dibuka"})
		return
	}
	defer file.Close()

	storedFile, err := os.CreateTemp(uploadDir, "attachment-*")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal membuat file attachment"})
		return
	}
	storedPath := storedFile.Name()
	fileSize, copyErr := io.Copy(storedFile, file)
	closeErr := storedFile.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(storedPath)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menyimpan file attachment"})
		return
	}

	attachment := models.Attachment{
		TaskID:   task.ID,
		UserID:   actorID,
		FileName: filepath.Base(header.Filename),
		FilePath: filepath.ToSlash(storedPath),
		FileType: header.Header.Get("Content-Type"),
		FileSize: fileSize,
	}
	if err := database.DB.Create(&attachment).Error; err != nil {
		_ = os.Remove(storedPath)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menyimpan data attachment", "error": err.Error()})
		return
	}
	if err := attachmentQuery().First(&attachment, attachment.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "File diunggah, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Attachment berhasil diunggah", "attachment": attachmentResponse(attachment)})
}

func GetAttachments(c *gin.Context) {
	_, task, _, ok := loadAttachmentContext(c)
	if !ok {
		return
	}
	var attachments []models.Attachment
	if err := attachmentQuery().Where("task_id = ?", task.ID).Order("id ASC").Find(&attachments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil attachment"})
		return
	}
	response := make([]AttachmentResponse, 0, len(attachments))
	for _, attachment := range attachments {
		response = append(response, attachmentResponse(attachment))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Attachment berhasil diambil", "attachments": response})
}

func GetAttachment(c *gin.Context) {
	_, task, _, ok := loadAttachmentContext(c)
	if !ok {
		return
	}
	attachment, ok := loadAttachment(c, task)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Attachment berhasil ditemukan", "attachment": attachmentResponse(attachment)})
}

func DownloadAttachment(c *gin.Context) {
	_, task, _, ok := loadAttachmentContext(c)
	if !ok {
		return
	}
	attachment, ok := loadAttachment(c, task)
	if !ok {
		return
	}
	c.FileAttachment(attachment.FilePath, attachment.FileName)
}

func DeleteAttachment(c *gin.Context) {
	project, task, actorID, ok := loadAttachmentContext(c)
	if !ok {
		return
	}
	attachment, ok := loadAttachment(c, task)
	if !ok {
		return
	}
	if attachment.UserID != actorID && project.OwnerID != actorID {
		var admin models.ProjectMember
		if err := database.DB.Where("project_id = ? AND user_id = ? AND role = ?", project.ID, actorID, "admin").First(&admin).Error; err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": "Kamu tidak memiliki akses untuk menghapus attachment ini"})
			return
		}
	}
	if err := os.Remove(filepath.FromSlash(attachment.FilePath)); err != nil && !os.IsNotExist(err) {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus file attachment"})
		return
	}
	if err := database.DB.Delete(&attachment).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "File dihapus, tetapi gagal menghapus data attachment"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Attachment berhasil dihapus"})
}
