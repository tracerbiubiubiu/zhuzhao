package router

import "github.com/gin-gonic/gin"

func mountRiskRoutes(biz *gin.RouterGroup, deps Deps) {
	// Phase 6 B2 第 6 项（D08/D09）风险登记与核实：
	// L1 = CasbinAuth（000089——页面行仅 GET，写端点挂 risk_*_btn 按钮行）；
	// L2/L3 与 C04 写事务重验在 service/risk。
	riskItems := biz.Group("/risk-items")
	{
		riskItems.GET("", deps.RiskHandler.List)
		riskItems.GET("/:id", deps.RiskHandler.Get)
		riskItems.GET("/:id/history", deps.RiskHandler.History)
		riskItems.GET("/:id/associations", deps.RiskHandler.Associations)
		riskItems.GET("/:id/asset", deps.RiskHandler.AssetEvidence)
		riskItems.GET("/ingest-receipts/:id", deps.RiskHandler.IngestReceipt)
		riskItems.GET("/operations/:id", deps.RiskHandler.OperationResult)
		riskItems.GET("/dispatch-operations/:id", deps.RiskDispatchHandler.OperationResult)
		riskItems.GET("/dispatch-statistics", deps.RiskDispatchHandler.DepartmentStats)
		riskItems.POST("/create", deps.RiskHandler.Create)
		riskItems.POST("/assess", deps.RiskHandler.Assess)
		riskItems.POST("/associate", deps.RiskHandler.Associate)
		riskItems.POST("/assign", deps.RiskHandler.Assign)
		riskItems.POST("/false-positive", deps.RiskHandler.FalsePositive)
		riskItems.POST("/dispatch-plan", deps.RiskDispatchHandler.DispatchPlan)
		riskItems.POST("/dispatch", deps.RiskDispatchHandler.Dispatch)
		riskItems.POST("/batch-dispatch", deps.RiskDispatchHandler.Dispatch)
		riskItems.GET("/remediation-context/:id", deps.RiskWorkflowHandler.Current)
		riskItems.GET("/remediation-operations/:id", deps.RiskWorkflowHandler.Receipt)
		riskItems.POST("/remediation-finish", deps.RiskWorkflowHandler.Finish)
		riskItems.POST("/remediation-review", deps.RiskWorkflowHandler.Review)
		riskItems.POST("/remediation-handoff", deps.RiskWorkflowHandler.Handoff)
		riskItems.POST("/remediation-accept-request", deps.RiskWorkflowHandler.RequestAcceptance)
		riskItems.POST("/remediation-accept-decision", deps.RiskWorkflowHandler.DecideAcceptance)
		riskItems.POST("/remediation-accept-rework", deps.RiskWorkflowHandler.ReworkAcceptance)
		riskItems.POST("/remediation-assign-handler", deps.RiskWorkflowHandler.AssignHandler)
		riskItems.POST("/remediation-accept-assignment", deps.RiskWorkflowHandler.AcceptAssignment)
	}
	biz.GET("/risk-suppressions", deps.RiskHandler.Suppressions)
	biz.POST("/risk-suppressions/remove", deps.RiskHandler.RemoveSuppression)
}
