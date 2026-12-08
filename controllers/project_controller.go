package controllers

import (
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gomanagement/database"
	"gomanagement/models"
	"net/http"
)

type CreateProjectRequest struct {
	WorkspaceID uint   `json:"workspace_id" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Key         string `json:"key" binding:"required"`
	Description string `json:"description"`
}

type UpdateProjectRequest struct {
	Name        string `json:"name" binding:"required"`
	Key         string `json:"key" binding:"required"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

func CreateProject(c *gin.Context) {
	var req CreateProjectRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "Data project tidak valid",
			"error":   err.Error(),
		})
		return
	}

	claims, exists := c.Get("claims")

	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User tidak terautentikasi",
		})
		return
	}

	jwtClaims := claims.(jwt.MapClaims)

	userIDFloat, ok := jwtClaims["user_id"].(float64)

	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User ID tidak valid",
		})
		return
	}

	userID := uint(userIDFloat)

	var workspace models.Workspace

	if err := database.DB.Where("id = ?", req.WorkspaceID).First(&workspace).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"message": "Workspace tidak ditemukan",
		})
		return
	}

	var member models.WorkspaceMember

	if err := database.DB.
		Where("workspace_id = ? AND user_id = ?", req.WorkspaceID, userID).
		First(&member).Error; err != nil {
		c.JSON(http.StatusForbidden, gin.H{
			"message": "Kamu bukan member workspace ini",
		})
		return
	}

	project := models.Project{
		WorkspaceID: req.WorkspaceID,
		OwnerID:     userID,
		Name:        req.Name,
		Key:         req.Key,
		Description: req.Description,
		Status:      "active",
	}

	if err := database.DB.Create(&project).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Gagal membuat project",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Project berhasil dibuat",
		"project": gin.H{
			"id":           project.ID,
			"workspace_id": project.WorkspaceID,
			"owner_id":     project.OwnerID,
			"name":         project.Name,
			"key":          project.Key,
			"description":  project.Description,
			"status":       project.Status,
		},
	})
}

func GetProjects(c *gin.Context) {
	claims, exists := c.Get("claims")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User tidak terautentikasi",
		})
		return
	}

	jwtClaims, ok := claims.(jwt.MapClaims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "Claims tidak valid",
		})
		return
	}

	userIDFloat, ok := jwtClaims["user_id"].(float64)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User ID tidak valid",
		})
		return
	}

	userID := uint(userIDFloat)

	var projects []models.Project

	err := database.DB.Joins("JOIN workspace_members ON workspace_members.workspace_id = projects.workspace_id").
		Where("workspace_members.user_id = ?", userID).
		Find(&projects).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Gagal mengambil project",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Project berhasil diambil",
		"projects": projects,
	})
}

func GetProjectDetail(c *gin.Context) {
	projectID := c.Param("id")

	claims, exists := c.Get("claims")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User tidak terautentikasi",
		})
		return
	}

	jwtClaims, ok := claims.(jwt.MapClaims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "Claims tidak valid",
		})
		return
	}

	userIDFloat, ok := jwtClaims["user_id"].(float64)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User ID tidak valid",
		})
		return
	}

	var project models.Project

	err := database.DB.Joins("JOIN workspace_members ON workspace_members.workspace_id = projects.workspace_id").
		Where("projects.id = ? AND workspace_members.user_id = ?", projectID, uint(userIDFloat)).
		First(&project).Error

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"message": "Project tidak ditemukan atau kamu tidak memiliki akses",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Project berhasil ditemukan",
		"project": project,
	})
}

func UpdateProject(c *gin.Context) {
	projectID := c.Param("id")

	claims, exists := c.Get("claims")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User tidak terautentikasi",
		})
		return
	}

	jwtClaims, ok := claims.(jwt.MapClaims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "Claims tidak valid",
		})
		return
	}

	userIDFloat, ok := jwtClaims["user_id"].(float64)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User ID tidak valid",
		})
		return
	}

	var project models.Project

	err := database.DB.Joins("JOIN workspace_members ON workspace_members.workspace_id = projects.workspace_id").
		Where("projects.id = ? AND workspace_members.user_id = ?", projectID, uint(userIDFloat)).
		First(&project).Error

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"message": "Project tidak ditemukan atau kamu tidak memiliki akses",
		})
		return
	}

	var req UpdateProjectRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "Data project tidak valid",
		})
		return
	}

	project.Name = req.Name
	project.Key = req.Key
	project.Description = req.Description

	if req.Status != "" {
		project.Status = req.Status
	}

	if err := database.DB.Save(&project).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Gagal memperbarui project",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Project berhasil diperbarui",
		"project": project,
	})
}

func DeleteProject(c *gin.Context) {
	projectID := c.Param("id")

	claims, exists := c.Get("claims")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User tidak terautentikasi",
		})
		return
	}

	jwtClaims, ok := claims.(jwt.MapClaims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "Claims tidak valid",
		})
		return
	}

	userIDFloat, ok := jwtClaims["user_id"].(float64)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User ID tidak valid",
		})
		return
	}

	var project models.Project

	err := database.DB.Joins("JOIN workspace_members ON workspace_members.workspace_id = projects.workspace_id").
		Where("projects.id = ? AND workspace_members.user_id = ?", projectID, uint(userIDFloat)).
		First(&project).Error

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"message": "Project tidak ditemukan atau kamu tidak memiliki akses",
		})
		return
	}

	if err := database.DB.Delete(&project).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Gagal menghapus project",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Project berhasil dihapus",
	})
}
