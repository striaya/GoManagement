package controllers

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type ActivityResponse struct {
	ID          uint      `json:"id"`
	UserID      uint      `json:"user_id"`
	ProjectID   *uint     `json:"project_id"`
	TaskID      *uint     `json:"task_id"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	User        struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"user"`
	Task *struct {
		ID         uint   `json:"id"`
		Title      string `json:"title"`
		TaskNumber int    `json:"task_number"`
	} `json:"task,omitempty"`
}

func recordActivity(userID, projectID uint, taskID *uint, action, description string) {
	activity := models.Activity{
		UserID:      userID,
		ProjectID:   &projectID,
		TaskID:      taskID,
		Action:      action,
		Description: description,
	}
	if err := database.DB.Create(&activity).Error; err != nil {
		log.Printf("gagal mencatat activity %q: %v", action, err)
	}
}

func activityQuery() *gorm.DB {
	return database.DB.
		Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "name")
		}).
		Preload("Task", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "title", "task_number")
		})
}

func activityResponse(activity models.Activity) ActivityResponse {
	var response ActivityResponse
	response.ID = activity.ID
	response.UserID = activity.UserID
	response.ProjectID = activity.ProjectID
	response.TaskID = activity.TaskID
	response.Action = activity.Action
	response.Description = activity.Description
	response.CreatedAt = activity.CreatedAt
	response.User.ID = activity.User.ID
	response.User.Name = activity.User.Name
	if activity.TaskID != nil && activity.Task.ID != 0 {
		response.Task = &struct {
			ID         uint   `json:"id"`
			Title      string `json:"title"`
			TaskNumber int    `json:"task_number"`
		}{ID: activity.Task.ID, Title: activity.Task.Title, TaskNumber: activity.Task.TaskNumber}
	}
	return response
}

func GetProjectActivities(c *gin.Context) {
	project, _, ok := loadTaskProject(c)
	if !ok {
		return
	}
	var activities []models.Activity
	if err := activityQuery().Where("project_id = ?", project.ID).Order("created_at DESC").Find(&activities).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil activity project"})
		return
	}
	response := make([]ActivityResponse, 0, len(activities))
	for _, activity := range activities {
		response = append(response, activityResponse(activity))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Activity project berhasil diambil", "activities": response})
}

func GetProjectActivity(c *gin.Context) {
	project, _, ok := loadTaskProject(c)
	if !ok {
		return
	}
	var activity models.Activity
	if err := activityQuery().Where("project_id = ? AND id = ?", project.ID, c.Param("activityId")).First(&activity).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Activity tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Activity berhasil ditemukan", "activity": activityResponse(activity)})
}
