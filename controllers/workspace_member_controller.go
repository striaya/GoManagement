package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gomanagement/database"
	"gomanagement/models"
	"gorm.io/gorm"
)

type AddWorkspaceMemberRequest struct {
	UserID uint   `json:"user_id" binding:"required"`
	Role   string `json:"role"`
}

type UpdateWorkspaceMemberRequest struct {
	Role string `json:"role" binding:"required"`
}

type WorkspaceMemberResponse struct {
	ID          uint   `json:"id"`
	WorkspaceID uint   `json:"workspace_id"`
	UserID      uint   `json:"user_id"`
	Role        string `json:"role"`
	CreatedAt   string `json:"created_at"`
	User        struct {
		ID     uint   `json:"id"`
		Name   string `json:"name"`
		Email  string `json:"email"`
		Avatar string `json:"avatar"`
	} `json:"user"`
}

func workspaceMemberResponse(member models.WorkspaceMember) WorkspaceMemberResponse {
	var response WorkspaceMemberResponse
	response.ID = member.ID
	response.WorkspaceID = member.WorkspaceID
	response.UserID = member.UserID
	response.Role = member.Role
	response.CreatedAt = member.CreatedAt.Format("2006-01-02T15:04:05Z07:00")
	response.User.ID = member.User.ID
	response.User.Name = member.User.Name
	response.User.Email = member.User.Email
	response.User.Avatar = member.User.Avatar
	return response
}

func workspaceMemberQuery() *gorm.DB {
	return database.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email", "avatar")
	})
}

func loadWorkspaceMemberContext(c *gin.Context) (models.Workspace, uint, models.WorkspaceMember, bool) {
	userID, ok := taskActorID(c)
	if !ok {
		return models.Workspace{}, 0, models.WorkspaceMember{}, false
	}

	var workspace models.Workspace
	if err := database.DB.First(&workspace, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Workspace tidak ditemukan"})
		return models.Workspace{}, 0, models.WorkspaceMember{}, false
	}

	var actorMembership models.WorkspaceMember
	err := database.DB.Where("workspace_id = ? AND user_id = ?", workspace.ID, userID).First(&actorMembership).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && workspace.OwnerID == userID {
		actorMembership = models.WorkspaceMember{WorkspaceID: workspace.ID, UserID: userID, Role: "owner"}
	} else if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"message": "Kamu bukan member workspace ini"})
		return models.Workspace{}, 0, models.WorkspaceMember{}, false
	}
	return workspace, userID, actorMembership, true
}

func canManageWorkspaceMembers(workspace models.Workspace, membership models.WorkspaceMember, userID uint) bool {
	return workspace.OwnerID == userID || membership.Role == "owner" || membership.Role == "admin"
}

func loadWorkspaceMember(c *gin.Context, workspaceID uint) (models.WorkspaceMember, bool) {
	var member models.WorkspaceMember
	if err := database.DB.Where("workspace_id = ? AND id = ?", workspaceID, c.Param("memberId")).First(&member).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Workspace member tidak ditemukan"})
		return models.WorkspaceMember{}, false
	}
	return member, true
}

func AddWorkspaceMember(c *gin.Context) {
	workspace, userID, actorMembership, ok := loadWorkspaceMemberContext(c)
	if !ok {
		return
	}
	if !canManageWorkspaceMembers(workspace, actorMembership, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya owner atau admin workspace yang dapat mengelola anggota"})
		return
	}

	var req AddWorkspaceMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Data anggota workspace tidak valid", "error": err.Error()})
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
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role workspace hanya boleh member atau admin"})
		return
	}

	var targetUser models.User
	if err := database.DB.First(&targetUser, req.UserID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "User tidak ditemukan"})
		return
	}
	var existing models.WorkspaceMember
	err := database.DB.Where("workspace_id = ? AND user_id = ?", workspace.ID, req.UserID).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "User sudah menjadi member workspace"})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal memeriksa keanggotaan workspace"})
		return
	}

	member := models.WorkspaceMember{WorkspaceID: workspace.ID, UserID: req.UserID, Role: req.Role}
	if err := database.DB.Create(&member).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menambahkan member workspace", "error": err.Error()})
		return
	}
	if err := workspaceMemberQuery().First(&member, member.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Member ditambahkan, tetapi gagal mengambil datanya"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Member workspace berhasil ditambahkan", "member": workspaceMemberResponse(member)})
}

func GetWorkspaceMembers(c *gin.Context) {
	workspace, _, _, ok := loadWorkspaceMemberContext(c)
	if !ok {
		return
	}
	var members []models.WorkspaceMember
	if err := workspaceMemberQuery().Where("workspace_id = ?", workspace.ID).Order("id ASC").Find(&members).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil member workspace"})
		return
	}
	response := make([]WorkspaceMemberResponse, 0, len(members))
	for _, member := range members {
		response = append(response, workspaceMemberResponse(member))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Member workspace berhasil diambil", "members": response})
}

func GetWorkspaceMember(c *gin.Context) {
	workspace, _, _, ok := loadWorkspaceMemberContext(c)
	if !ok {
		return
	}
	member, ok := loadWorkspaceMember(c, workspace.ID)
	if !ok {
		return
	}
	if err := workspaceMemberQuery().First(&member, member.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengambil detail member workspace"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Member workspace berhasil ditemukan", "member": workspaceMemberResponse(member)})
}

func UpdateWorkspaceMember(c *gin.Context) {
	workspace, userID, actorMembership, ok := loadWorkspaceMemberContext(c)
	if !ok {
		return
	}
	if !canManageWorkspaceMembers(workspace, actorMembership, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya owner atau admin workspace yang dapat mengelola anggota"})
		return
	}
	member, ok := loadWorkspaceMember(c, workspace.ID)
	if !ok {
		return
	}
	if member.UserID == workspace.OwnerID || member.Role == "owner" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role owner workspace tidak dapat diubah"})
		return
	}
	var req UpdateWorkspaceMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role workspace tidak valid", "error": err.Error()})
		return
	}
	if req.Role != "member" && req.Role != "admin" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Role workspace hanya boleh member atau admin"})
		return
	}
	member.Role = req.Role
	if err := database.DB.Save(&member).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal mengubah role member workspace"})
		return
	}
	if err := workspaceMemberQuery().First(&member, member.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Role diubah, tetapi gagal mengambil data member"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Role member workspace berhasil diubah", "member": workspaceMemberResponse(member)})
}

func DeleteWorkspaceMember(c *gin.Context) {
	workspace, userID, actorMembership, ok := loadWorkspaceMemberContext(c)
	if !ok {
		return
	}
	if !canManageWorkspaceMembers(workspace, actorMembership, userID) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Hanya owner atau admin workspace yang dapat mengelola anggota"})
		return
	}
	member, ok := loadWorkspaceMember(c, workspace.ID)
	if !ok {
		return
	}
	if member.UserID == workspace.OwnerID || member.Role == "owner" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Owner workspace tidak dapat dihapus dari daftar anggota"})
		return
	}
	if err := database.DB.Delete(&member).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Gagal menghapus member workspace"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Member workspace berhasil dihapus"})
}
