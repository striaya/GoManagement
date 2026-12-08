package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type ProjectMemberUser struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
}

type ProjectMemberResponse struct {
	ID        uint              `json:"id"`
	ProjectID uint              `json:"project_id"`
	UserID    uint              `json:"user_id"`
	Role      string            `json:"role"`
	CreatedAt string            `json:"created_at"`
	User      ProjectMemberUser `json:"user"`
}

type AddProjectMemberRequest struct {
	UserID uint   `json:"user_id" binding:"required"`
	Role   string `json:"role"`
}

type UpdateProjectMemberRequest struct {
	Role string `json:"role" binding:"required"`
}

func projectMemberActorID(c *gin.Context) (uint, bool) {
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

func loadProjectMemberContext(c *gin.Context) (models.Project, uint, models.WorkspaceMember, bool) {
	userID, ok := projectMemberActorID(c)
	if !ok {
		return models.Project{}, 0, models.WorkspaceMember{}, false
	}

	var project models.Project
	if err := database.DB.First(&project, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Project tidak ditemukan"})
		return models.Project{}, 0, models.WorkspaceMember{}, false
	}

	var workspaceMember models.WorkspaceMember
	if err := database.DB.Where("workspace_id = ? AND user_id = ?", project.WorkspaceID, userID).
		First(&workspaceMember).Error; err != nil {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu bukan member workspace project ini"})
		return models.Project{}, 0, models.WorkspaceMember{}, false
	}

	return project, userID, workspaceMember, true
}

func canManageProjectMembers(project models.Project, workspaceMember models.WorkspaceMember, userID uint) bool {
	return project.OwnerID == userID || workspaceMember.Role == "owner"
}

func projectMemberResponse(member models.ProjectMember) ProjectMemberResponse {
	return ProjectMemberResponse{
		ID:        member.ID,
		ProjectID: member.ProjectID,
		UserID:    member.UserID,
		Role:      member.Role,
		CreatedAt: member.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		User: ProjectMemberUser{
			ID:     member.User.ID,
			Name:   member.User.Name,
			Email:  member.User.Email,
			Avatar: member.User.Avatar,
		},
	}
}

func AddProjectMember(c *gin.Context) {
	project, userID, workspaceMember, ok := loadProjectMemberContext(c)
	if !ok {
		return
	}
	if !canManageProjectMembers(project, workspaceMember, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik project atau owner workspace yang dapat mengelola anggota"})
		return
	}

	var req AddProjectMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data anggota tidak valid", "error": err.Error()})
		return
	}
	if req.UserID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "user_id wajib diisi"})
		return
	}
	if req.Role == "" {
		req.Role = "member"
	}
	if req.Role != "member" && req.Role != "admin" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role project hanya boleh member atau admin"})
		return
	}

	var targetWorkspaceMember models.WorkspaceMember
	if err := database.DB.Where("workspace_id = ? AND user_id = ?", project.WorkspaceID, req.UserID).
		First(&targetWorkspaceMember).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "User harus menjadi member workspace terlebih dahulu"})
		return
	}

	var existing models.ProjectMember
	if err := database.DB.Where("project_id = ? AND user_id = ?", project.ID, req.UserID).
		First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "User sudah menjadi member project"})
		return
	} else if err != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa anggota project"})
		return
	}

	member := models.ProjectMember{ProjectID: project.ID, UserID: req.UserID, Role: req.Role}
	if err := database.DB.Preload("User").Create(&member).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menambahkan anggota project", "error": err.Error()})
		return
	}
	if err := database.DB.Preload("User").First(&member, member.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Anggota ditambahkan, tetapi gagal mengambil datanya"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Anggota project berhasil ditambahkan", "member": projectMemberResponse(member)})
}

func GetProjectMembers(c *gin.Context) {
	project, _, _, ok := loadProjectMemberContext(c)
	if !ok {
		return
	}

	var members []models.ProjectMember
	if err := database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email", "avatar")
	}).Where("project_id = ?", project.ID).Order("id ASC").Find(&members).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil anggota project"})
		return
	}

	response := make([]ProjectMemberResponse, 0, len(members))
	for _, member := range members {
		response = append(response, projectMemberResponse(member))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Anggota project berhasil diambil", "members": response})
}

func GetProjectMember(c *gin.Context) {
	project, _, _, ok := loadProjectMemberContext(c)
	if !ok {
		return
	}

	var member models.ProjectMember
	err := database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email", "avatar")
	}).Where("project_id = ? AND id = ?", project.ID, c.Param("memberId")).First(&member).Error
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Anggota project tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Anggota project berhasil ditemukan", "member": projectMemberResponse(member)})
}

func UpdateProjectMember(c *gin.Context) {
	project, userID, workspaceMember, ok := loadProjectMemberContext(c)
	if !ok {
		return
	}
	if !canManageProjectMembers(project, workspaceMember, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik project atau owner workspace yang dapat mengelola anggota"})
		return
	}

	var req UpdateProjectMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data role tidak valid", "error": err.Error()})
		return
	}
	if req.Role != "member" && req.Role != "admin" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role project hanya boleh member atau admin"})
		return
	}

	var member models.ProjectMember
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("memberId")).First(&member).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Anggota project tidak ditemukan"})
		return
	}
	if member.UserID == project.OwnerID {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role pemilik project tidak dapat diubah melalui endpoint ini"})
		return
	}

	member.Role = req.Role
	if err := database.DB.Save(&member).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengubah role anggota project"})
		return
	}
	database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email", "avatar")
	}).First(&member, member.ID)

	c.JSON(http.StatusOK, gin.H{"message": "Role anggota project berhasil diubah", "member": projectMemberResponse(member)})
}

func DeleteProjectMember(c *gin.Context) {
	project, userID, workspaceMember, ok := loadProjectMemberContext(c)
	if !ok {
		return
	}
	if !canManageProjectMembers(project, workspaceMember, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya pemilik project atau owner workspace yang dapat mengelola anggota"})
		return
	}

	var member models.ProjectMember
	if err := database.DB.Where("project_id = ? AND id = ?", project.ID, c.Param("memberId")).First(&member).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Anggota project tidak ditemukan"})
		return
	}
	if member.UserID == project.OwnerID {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Pemilik project tidak dapat dihapus dari daftar anggota"})
		return
	}
	if err := database.DB.Delete(&member).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus anggota project"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Anggota project berhasil dihapus"})
}
