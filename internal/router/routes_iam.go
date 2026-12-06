package router

import "github.com/gin-gonic/gin"

func mountIAMRoutes(biz *gin.RouterGroup, deps Deps) {
	// 用户模块
	users := biz.Group("/users")
	{
		users.GET("", deps.UserHandler.List)
		users.POST("", deps.UserHandler.Create)
		users.GET("/:id", deps.UserHandler.Get)
		users.POST("/update", deps.UserHandler.Update)
		users.POST("/delete", deps.UserHandler.Delete)
		users.POST("/status", deps.UserHandler.UpdateStatus)
		users.POST("/roles", deps.UserHandler.SetRoles)
		users.POST("/password/reset", deps.UserHandler.ResetPassword)
		users.POST("/orgs", deps.UserHandler.SetUserOrgs)
		users.GET("/:id/orgs", deps.UserHandler.GetUserOrgs)
		users.GET("/:id/roles", deps.UserHandler.GetUserRoles)
	}

	// 角色模块
	roles := biz.Group("/roles")
	{
		roles.GET("", deps.RoleHandler.List)
		roles.POST("", deps.RoleHandler.Create)
		roles.GET("/:id", deps.RoleHandler.Get)
		roles.POST("/update", deps.RoleHandler.Update)
		roles.POST("/delete", deps.RoleHandler.Delete)
		roles.POST("/menus", deps.RoleHandler.AssignMenus)
		roles.GET("/:id/menus", deps.RoleHandler.GetMenus)
		roles.GET("/:id/permissions", deps.RoleHandler.GetPermissions)
	}

	// 组织模块
	orgs := biz.Group("/orgs")
	{
		orgs.GET("", deps.OrgHandler.GetTree)
		orgs.POST("", deps.OrgHandler.Create)
		orgs.GET("/:id", deps.OrgHandler.Get)
		orgs.POST("/update", deps.OrgHandler.Update)
		orgs.POST("/move", deps.OrgHandler.Move)
		orgs.GET("/:id/members", deps.OrgHandler.GetMembers)

	}

	// 菜单模块
	menus := biz.Group("/menus")
	{
		// W1（P4-W1 词表只读化）：三写接口删除——菜单行全走种子迁移
		//（GET 树/详情保留=角色分配数据源；应急隐藏正确姿势=角色解绑，runbook）
		menus.GET("", deps.MenuHandler.GetTree)

		menus.GET("/:id", deps.MenuHandler.Get)
	}
}
