package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
)

type NotificationResponse struct {
	ID        uint   `json:"id"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	Type      string `json:"type"`
	IsRead    bool   `json:"is_read"`
	CreatedAt string `json:"created_at"`
}

func notificationResponse(notification models.Notification) NotificationResponse {
	return NotificationResponse{
		ID:        notification.ID,
		Title:     notification.Title,
		Message:   notification.Message,
		Type:      notification.Type,
		IsRead:    notification.IsRead,
		CreatedAt: notification.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func GetNotifications(c *gin.Context) {
	userID, ok := taskActorID(c)
	if !ok {
		return
	}
	var notifications []models.Notification
	if err := database.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&notifications).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil notifikasi"})
		return
	}
	var unreadCount int64
	if err := database.DB.Model(&models.Notification{}).Where("user_id = ? AND is_read = ?", userID, false).Count(&unreadCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghitung notifikasi yang belum dibaca"})
		return
	}
	response := make([]NotificationResponse, 0, len(notifications))
	for _, notification := range notifications {
		response = append(response, notificationResponse(notification))
	}
	c.JSON(http.StatusOK, gin.H{
		"message":       "Notifikasi berhasil diambil",
		"unread_count":  unreadCount,
		"notifications": response,
	})
}

func GetNotification(c *gin.Context) {
	userID, ok := taskActorID(c)
	if !ok {
		return
	}
	var notification models.Notification
	if err := database.DB.Where("user_id = ? AND id = ?", userID, c.Param("notificationId")).First(&notification).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Notifikasi tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Notifikasi berhasil ditemukan", "notification": notificationResponse(notification)})
}

func MarkNotificationRead(c *gin.Context) {
	userID, ok := taskActorID(c)
	if !ok {
		return
	}
	result := database.DB.Model(&models.Notification{}).
		Where("user_id = ? AND id = ?", userID, c.Param("notificationId")).
		Update("is_read", true)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menandai notifikasi sudah dibaca"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "Notifikasi tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Notifikasi ditandai sudah dibaca"})
}

func MarkAllNotificationsRead(c *gin.Context) {
	userID, ok := taskActorID(c)
	if !ok {
		return
	}
	result := database.DB.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Update("is_read", true)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menandai semua notifikasi sudah dibaca"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Semua notifikasi ditandai sudah dibaca", "updated": result.RowsAffected})
}

func DeleteNotification(c *gin.Context) {
	userID, ok := taskActorID(c)
	if !ok {
		return
	}
	result := database.DB.Where("user_id = ? AND id = ?", userID, c.Param("notificationId")).
		Delete(&models.Notification{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus notifikasi"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "Notifikasi tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Notifikasi berhasil dihapus"})
}
