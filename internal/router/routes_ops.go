package router

import "github.com/gin-gonic/gin"

func mountOpsRoutes(biz *gin.RouterGroup, deps Deps) {
	// 审计日志
	audit := biz.Group("/audit")
	{
		// P4-8：panic 聚合查询+运行时路由对账（audit:read 面）
		audit.GET("/panics", deps.OpsHandler.ListPanics)
		audit.GET("/reconcile", deps.OpsHandler.Reconcile)
	}
	{
		audit.GET("/logs", deps.AuditHandler.ListLogs)
	}

	// S10 B10-4 cron 可观测面（10 号 A.5——只读；L1=biz 组 Casbin，
	// menu_apis 绑 audit_log 行与审计读同码——运维观测随审计页族）
	biz.GET("/system/cron-status", deps.SystemHandler.CronStatus)

	// S9 B9-1 情报查询（biz 组 L1=intel:query 码；限流独立桶
	// 镜像保护上游配额——A.4 双保险）
	biz.GET("/intel/query", deps.IntelHandler.Query)

	// B5-6 配置化设置管理（05 号 A.4 #6——biz 组走 CasbinAuth：
	// GET 绑 system_setting 页面行 / POST 绑 system_setting_update 按钮行）
	{
		biz.GET("/system/settings", deps.SettingsHandler.List)
		biz.POST("/system/settings/update", deps.SettingsHandler.Update)
		biz.POST("/system/settings/reset", deps.SettingsHandler.Reset)
	}

	// 任务管理（E-④，task:submit/read/manage；代理 taskrunner API）
	tasks := biz.Group("/tasks")
	{
		tasks.POST("", deps.TaskrunnerHandler.Submit)
		tasks.GET("/:id", deps.TaskrunnerHandler.GetTask)
		tasks.POST("/cancel", deps.TaskrunnerHandler.Cancel)
		tasks.POST("/retry", deps.TaskrunnerHandler.Retry)
	}
	biz.GET("/runs", deps.TaskrunnerHandler.ListRuns)
	biz.GET("/dead-letters", deps.TaskrunnerHandler.DeadLetters)
	jobs := biz.Group("/jobs")
	{
		// S4 B4-1：动作清单只读端点（本地注册表直读非代理——L1=task:read
		// 经 menu_apis 000066；operator 提交选单口径）
		jobs.GET("/actions", deps.TaskrunnerHandler.ListActions)
		jobs.GET("", deps.TaskrunnerHandler.ListJobs)
		jobs.POST("", deps.TaskrunnerHandler.CreateJob)
		jobs.POST("/update", deps.TaskrunnerHandler.UpdateJob)
		jobs.POST("/trigger", deps.TaskrunnerHandler.Trigger)
	}

	// P4-3 字典（000034 词表：页面 dict:read+写按钮 dict:manage；消费端点挂页面行）
	dicts := biz.Group("/dicts")
	{
		dicts.GET("", deps.DictHandler.ListTypes)
		dicts.POST("", deps.DictHandler.CreateType)
		dicts.POST("/update", deps.DictHandler.UpdateType)
		dicts.POST("/delete", deps.DictHandler.DeleteType)
	}
	dictItems := biz.Group("/dict-items")
	{
		dictItems.GET("", deps.DictHandler.ListItems)
		dictItems.POST("", deps.DictHandler.CreateItem)
		dictItems.POST("/update", deps.DictHandler.UpdateItem)
		dictItems.POST("/delete", deps.DictHandler.DeleteItem)
	}

	// P4-2 通知配置管理面（菜单 system_notification——visible=false 过渡态，配置页后补）
	notifications := biz.Group("/notifications")
	{
		notifications.GET("", deps.NotificationHandler.List)
		notifications.POST("", deps.NotificationHandler.Create)
		notifications.POST("/update", deps.NotificationHandler.Update)
		notifications.POST("/delete", deps.NotificationHandler.Delete)
	}

}
