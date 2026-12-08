package main

import (
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gomanagement/controllers"
	"gomanagement/database"
	"gomanagement/middleware"
	"gomanagement/models"
	"gomanagement/seeders"
	"net/http"
)

func main() {
	if err := godotenv.Load(); err != nil {
		panic("Gagal membaca file .env")
	}

	database.Connect()

	database.DB.AutoMigrate(
		&models.Role{},
		&models.User{},
		&models.Workspace{},
		&models.WorkspaceMember{},
		&models.Project{},
		&models.ProjectMember{},
		&models.Status{},
		&models.Priority{},
		&models.Task{},
		&models.TaskAssignee{},
		&models.Comment{},
		&models.Attachment{},
		&models.Label{},
		&models.TaskLabel{},
		&models.Checklist{},
		&models.ChecklistItem{},
		&models.Notification{},
		&models.Activity{},
		&models.CalendarEvent{},
		&models.TimeEntry{},
	)
	seeders.SeedRoles()
	seeders.SeedDatabase()
	router := gin.Default()

	//Auth
	router.POST("/api/register", controllers.Register)
	router.POST("/api/login", controllers.Login)

	//Workspace
	router.POST(
		"api/workspaces",
		middleware.Auth(),
		controllers.CreateWorkspace,
	)
	router.GET(
		"api/workspaces",
		middleware.Auth(),
		controllers.GetWorkspaces,
	)
	router.GET(
		"/api/workspaces/:id",
		middleware.Auth(),
		controllers.GetWorkspace,
	)
	router.PUT(
		"/api/workspaces/:id",
		middleware.Auth(),
		controllers.UpdateWorkspace,
	)
	router.DELETE(
		"/api/workspaces/:id",
		middleware.Auth(),
		controllers.DeleteWorkspace,
	)

	//Project
	router.POST(
		"/api/projects",
		middleware.Auth(),
		controllers.CreateProject,
	)
	router.GET(
		"/api/projects",
		middleware.Auth(),
		controllers.GetProjects,
	)
	router.GET(
		"/api/projects/:id",
		middleware.Auth(),
		controllers.GetProjectDetail,
	)
	router.PUT(
		"/api/projects/:id",
		middleware.Auth(),
		controllers.UpdateProject,
	)
	router.DELETE(
		"/api/projects/:id",
		middleware.Auth(),
		controllers.DeleteProject,
	)

	//ProjectMember
	router.POST(
		"/api/projects/:id/members",
		middleware.Auth(),
		controllers.AddProjectMember,
	)
	router.GET(
		"/api/projects/:id/members",
		middleware.Auth(),
		controllers.GetProjectMembers,
	)
	router.GET(
		"/api/projects/:id/members/:memberId",
		middleware.Auth(),
		controllers.GetProjectMember,
	)
	router.PUT(
		"/api/projects/:id/members/:memberId",
		middleware.Auth(),
		controllers.UpdateProjectMember,
	)
	router.DELETE(
		"/api/projects/:id/members/:memberId",
		middleware.Auth(),
		controllers.DeleteProjectMember,
	)

	//Task
	router.POST(
		"/api/projects/:id/tasks",
		middleware.Auth(),
		controllers.CreateTask,
	)
	router.GET(
		"/api/projects/:id/tasks",
		middleware.Auth(),
		controllers.GetTasks,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId",
		middleware.Auth(),
		controllers.GetTask,
	)
	router.PUT(
		"/api/projects/:id/tasks/:taskId",
		middleware.Auth(),
		controllers.UpdateTask,
	)
	router.DELETE(
		"/api/projects/:id/tasks/:taskId",
		middleware.Auth(),
		controllers.DeleteTask,
	)
	//TaskAssignee
	router.POST(
		"/api/projects/:id/tasks/:taskId/assignees",
		middleware.Auth(),
		controllers.AddTaskAssignee,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/assignees",
		middleware.Auth(),
		controllers.GetTaskAssignees,
	)
	router.DELETE(
		"/api/projects/:id/tasks/:taskId/assignees/:assigneeId",
		middleware.Auth(),
		controllers.DeleteTaskAssignee,
	)
	//Comment
	router.POST(
		"/api/projects/:id/tasks/:taskId/comments",
		middleware.Auth(),
		controllers.CreateComment,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/comments",
		middleware.Auth(),
		controllers.GetComments,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/comments/:commentId",
		middleware.Auth(),
		controllers.GetComment,
	)
	router.PUT(
		"/api/projects/:id/tasks/:taskId/comments/:commentId",
		middleware.Auth(),
		controllers.UpdateComment,
	)
	router.DELETE(
		"/api/projects/:id/tasks/:taskId/comments/:commentId",
		middleware.Auth(),
		controllers.DeleteComment,
	)

	//Checklist
	router.POST(
		"/api/projects/:id/tasks/:taskId/checklists",
		middleware.Auth(),
		controllers.CreateChecklist,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/checklists",
		middleware.Auth(),
		controllers.GetChecklists,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/checklists/:checklistId",
		middleware.Auth(),
		controllers.GetChecklist,
	)
	router.PUT(
		"/api/projects/:id/tasks/:taskId/checklists/:checklistId",
		middleware.Auth(),
		controllers.UpdateChecklist,
	)
	router.DELETE(
		"/api/projects/:id/tasks/:taskId/checklists/:checklistId",
		middleware.Auth(),
		controllers.DeleteChecklist,
	)
	router.POST(
		"/api/projects/:id/tasks/:taskId/checklists/:checklistId/items",
		middleware.Auth(),
		controllers.AddChecklistItem,
	)
	router.PUT(
		"/api/projects/:id/tasks/:taskId/checklists/:checklistId/items/:itemId",
		middleware.Auth(),
		controllers.UpdateChecklistItem,
	)
	router.DELETE(
		"/api/projects/:id/tasks/:taskId/checklists/:checklistId/items/:itemId",
		middleware.Auth(),
		controllers.DeleteChecklistItem,
	)
	//Attachment
	router.POST(
		"/api/projects/:id/tasks/:taskId/attachments",
		middleware.Auth(),
		controllers.CreateAttachment,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/attachments",
		middleware.Auth(),
		controllers.GetAttachments,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/attachments/:attachmentId",
		middleware.Auth(),
		controllers.GetAttachment,
	)
	router.GET(
		"/api/projects/:id/tasks/:taskId/attachments/:attachmentId/download",
		middleware.Auth(),
		controllers.DownloadAttachment,
	)
	router.DELETE(
		"/api/projects/:id/tasks/:taskId/attachments/:attachmentId",
		middleware.Auth(),
		controllers.DeleteAttachment,
	)

	//Profile
	router.GET(
		"/api/profile",
		middleware.Auth(),
		controllers.Profile,
	)

	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "Gomanagement API running",
		})
	})

	router.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "API is healthy",
		})
	})

	router.Run(":8080")
}
