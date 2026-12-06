package router

import "github.com/gin-gonic/gin"

func mountTicketRoutes(biz, selfService *gin.RouterGroup, deps Deps) {
	tickets := biz.Group("/tickets")
	{
		tickets.GET("", deps.TicketHandler.List)
		tickets.GET("/stats", deps.TicketHandler.Stats)
		tickets.POST("", deps.TicketHandler.Create)
		tickets.GET("/:id", deps.TicketHandler.Get)
		tickets.POST("/update", deps.TicketHandler.Update)
		tickets.POST("/close", deps.TicketHandler.Close)
		// S3a B3-1：统一转换执行端点 + 可用转换查询（L1=ticket:read 码受众
		// 与既有操作同面——condition 细粒度在服务端 checkCondition 判）
		tickets.POST("/transfer", deps.TicketHandler.Transfer)
		tickets.POST("/withdraw", deps.TicketHandler.Withdraw)
		tickets.POST("/transition", deps.TicketHandler.Transition)
		tickets.GET("/:id/transitions/available", deps.TicketHandler.ListAvailableTransitions)
		tickets.GET("/:id/actions", deps.TicketHandler.AvailableActions)
		tickets.POST("/assign", deps.TicketHandler.Assign)
		tickets.POST("/delete", deps.TicketHandler.Delete)
		tickets.GET("/:id/comments", deps.TicketHandler.ListComments)
		tickets.POST("/comments", deps.TicketHandler.CreateComment)
		tickets.POST("/notes", deps.TicketHandler.CreateNote)
		tickets.GET("/:id/relations", deps.TicketHandler.ListRelations)
		tickets.POST("/relations", deps.TicketHandler.CreateRelation)
		// phase5 S5 五端点已移 authed 级 SelfService 标记组（storageSelf，
		// 见 files 组后）——S5 评审 P0-1：biz 无标记时普通角色被 Casbin 全拦
	}

	// 工单元数据（类型/模板）
	ticketMeta := biz.Group("")
	{
		ticketMeta.GET("/ticket-types", deps.TicketHandler.ListTicketConfigurationTypes)
		ticketMeta.GET("/ticket-types/:code/fields", deps.TicketHandler.GetTicketDefinitionDraftFields)
		ticketMeta.GET("/ticket-types/:code/published", deps.TicketHandler.GetPublishedTicketForm)
		ticketMeta.POST("/ticket-types/definitions/plan", deps.TicketHandler.PlanTicketDefinition)
		ticketMeta.POST("/ticket-types/definitions/publish", deps.TicketHandler.PublishTicketDefinition)
		ticketMeta.GET("/ticket-types/config-promotion/export", deps.TicketHandler.ExportTicketPromotion)
		ticketMeta.GET("/ticket-types/config-promotion/review", deps.TicketHandler.ReviewTicketPromotion)
		ticketMeta.POST("/ticket-types/config-promotion/plan", deps.TicketHandler.PlanTicketPromotion)
		ticketMeta.POST("/ticket-types/config-promotion/apply", deps.TicketHandler.ApplyTicketPromotion)
		ticketMeta.GET("/ticket-templates", deps.TicketHandler.ListTicketTemplates)
		ticketMeta.GET("/ticket-templates/:code", deps.TicketHandler.GetTicketTemplate)
		// IW3/BK-18：类型/字段/模板管理（permission = ticket:type:manage，
		// L1 admin/superadmin matcher 通配；operator 经类型配置页 AssignMenus 放行）
		ticketMeta.POST("/ticket-types", deps.TicketHandler.CreateTicketType)
		// W1（BK-18 整改，000030）：PUT/DELETE 全仓清零——POST zhuzhao 风格
		//（code 入 body；standards §3-2 URL 不携带业务信息）
		ticketMeta.POST("/ticket-types/update", deps.TicketHandler.UpdateTicketType)
		ticketMeta.POST("/ticket-types/delete", deps.TicketHandler.DeleteTicketType)
		ticketMeta.POST("/ticket-types/fields/replace", deps.TicketHandler.ReplaceTicketTypeFields)
		// B1-7 批2 归位管理组（01 号 §3.4 拍板）：锁死后破坏性告警面消亡，
		// 仅剩新增 required/软提示两件的在途量提醒——「能改字段即可看影响」，
		// 与 fields/replace 同组；撤 SelfService 挂法（F-D-1 方向修正）。
		ticketMeta.GET("/ticket-types/:code/fields/impact", deps.TicketHandler.FieldImpact)
		ticketMeta.POST("/ticket-templates", deps.TicketHandler.CreateTicketTemplate)
		ticketMeta.POST("/ticket-templates/update", deps.TicketHandler.UpdateTicketTemplate)
		ticketMeta.POST("/ticket-templates/delete", deps.TicketHandler.DeleteTicketTemplate)

		// S3a B3-2：自动分派规则 CRUD（类型管理页族扩展——零新码，拍板③
		// 权限沿用 ticket:type:manage）
		ticketMeta.GET("/assignment-rules", deps.TicketHandler.ListAssignmentRules)
		ticketMeta.POST("/assignment-rules", deps.TicketHandler.CreateAssignmentRule)
		ticketMeta.POST("/assignment-rules/delete", deps.TicketHandler.DeleteAssignmentRule)
		ticketMeta.POST("/assignment-rules/enabled", deps.TicketHandler.UpdateAssignmentRuleEnabled)

		// S6 B6-3 消息模板管理（通知中心页面族——自 S4 迁入）
		ticketMeta.GET("/message-templates", deps.MessageTemplateHandler.List)
		ticketMeta.POST("/message-templates", deps.MessageTemplateHandler.Create)
		ticketMeta.POST("/message-templates/update", deps.MessageTemplateHandler.Update)
		ticketMeta.POST("/message-templates/preview", deps.MessageTemplateHandler.Preview)
		ticketMeta.POST("/message-templates/delete", deps.MessageTemplateHandler.Delete)

		// S6 B6-3 增强批：用户通知偏好自服务（登录态——非管理面）
		selfService.GET("/ticket-types/:code/fields/variables", deps.MessageTemplateHandler.Variables)
		selfService.GET("/me/notification-optouts", deps.NotificationPrefHandler.ListOptouts)
		selfService.POST("/me/notification-optouts", deps.NotificationPrefHandler.SetOptout)

		// S6 B6-6 消息管理（发送记录 + 订阅规则）
		ticketMeta.GET("/message-logs", deps.MessageAdminHandler.ListLogs)
		ticketMeta.GET("/message-rules", deps.MessageAdminHandler.ListRules)
		ticketMeta.POST("/message-rules", deps.MessageAdminHandler.UpsertRule)
		ticketMeta.POST("/message-rules/delete", deps.MessageAdminHandler.DeleteRule)
	}
}
