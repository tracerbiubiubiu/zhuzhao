package handler

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tracerbiubiubiu/zhuzhao-utils/response"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	ticketsvc "github.com/tracerbiubiubiu/zhuzhao/internal/service/ticket"
)

func (h *TicketHandler) ListTicketTypes(c *gin.Context) {
	types, err := h.ticketService.ListTicketTypes(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"types": types})
}

// FieldImpact godoc
//
//	@Summary		字段在途影响分析（全量替换前的变更代价）
//	@Description	每字段在途工单使用计数（非终态单 custom_data 含该键）——被删字段的在途数即变更代价
//	@Tags			ticket
//	@Produce		json
//	@Param			code	path string true "类型编码"
//	@Success		200	{object}	response.Response{data=map[string]int}
//	@Router			/api/v1/ticket-types/{code}/fields/impact [get]
func (h *TicketHandler) FieldImpact(c *gin.Context) {
	impact, err := h.ticketService.FieldImpact(c.Request.Context(), c.Param("code"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, impact)
}

// ListTicketTypeFields GET /api/v1/ticket-types/:code/fields
//
//	@Summary	工单类型字段定义
//	@Tags		ticket
//	@Produce	json
//	@Param		code	path		string	true	"工单类型编码"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-types/{code}/fields [get]
func (h *TicketHandler) ListTicketTypeFields(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		response.BadRequest(c, "无效的工单类型编码")
		return
	}
	fields, err := h.ticketService.ListTicketTypeFields(c.Request.Context(), code)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"fields": fields})
}

// ListTicketTemplates GET /api/v1/ticket-templates
//
//	@Summary	工单模板列表
//	@Tags		ticket
//	@Produce	json
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/ticket-templates [get]
func (h *TicketHandler) ListTicketTemplates(c *gin.Context) {
	templates, err := h.ticketService.ListTicketTemplates(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"templates": templates})
}

// GetTicketTemplate GET /api/v1/ticket-templates/:code
//
//	@Summary	工单模板详情
//	@Tags		ticket
//	@Produce	json
//	@Param		code	path		string	true	"模板编码"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-templates/{code} [get]
func (h *TicketHandler) GetTicketTemplate(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		response.BadRequest(c, "无效的模板编码")
		return
	}
	tmpl, err := h.ticketService.GetTicketTemplate(c.Request.Context(), code)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, tmpl)
}

// ===== IW3/BK-18：类型/字段/模板管理（管理端，permission = ticket:type:manage） =====

// CreateTicketType POST /api/v1/ticket-types
//
//	@Summary	新建工单类型
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req	body	model.CreateTicketTypeRequest	true	"类型定义"
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/ticket-types [post]
func (h *TicketHandler) CreateTicketType(c *gin.Context) {
	var req model.CreateTicketTypeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	t, err := h.ticketService.CreateTicketType(c.Request.Context(), &req)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, t)
}

// UpdateTicketType POST /api/v1/ticket-types/update
//
//	@Summary	更新工单类型（patch；code 不可改）
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req		body	model.UpdateTicketTypeRequest	true	"更新内容"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-types/update [post]
func (h *TicketHandler) UpdateTicketType(c *gin.Context) {
	// W1（BK-18 整改）：POST /ticket-types/update——req.Code 入 body（binding required）
	var req model.UpdateTicketTypeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	t, err := h.ticketService.UpdateTicketType(c.Request.Context(), req.Code, &req)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, t)
}

// DeleteTicketType POST /api/v1/ticket-types/delete
//
//	@Summary	删除工单类型（有工单/模板引用禁删 → 409）
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req		body	model.DeleteByCodeRequest	true	"编码与可选稳定目标条件"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-types/delete [post]
func (h *TicketHandler) DeleteTicketType(c *gin.Context) {
	// W1（BK-18 整改）：POST /ticket-types/delete——code 入 body
	var req model.DeleteByCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "code 必填")
		return
	}
	if err := h.ticketService.DeleteTicketType(c.Request.Context(), req.Code, ticketsvc.ConfigTarget{ID: req.ID, Version: req.Version}); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, nil)
}

// ReplaceTicketTypeFields POST /api/v1/ticket-types/fields/replace
//
//	@Summary	全量替换类型字段集
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req		body	model.ReplaceTypeFieldsRequest	true	"字段集"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-types/fields/replace [post]
func (h *TicketHandler) ReplaceTicketTypeFields(c *gin.Context) {
	// W1（BK-18 整改）：POST /ticket-types/fields/replace——req.Code 入 body
	var req model.ReplaceTypeFieldsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	ws, err := h.ticketService.ReplaceTicketTypeFields(c.Request.Context(), req.Code, &req)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	fields, err := h.ticketService.ListTicketTypeFieldsAdmin(c.Request.Context(), req.Code)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	if len(ws) > 0 {
		// B1-7 批2 软提示：data 契约不变（仍是字段数组，ui 零改），提示走
		// envelope.message——结构化字段随 ui 批3 再议（跨仓同窗纪律）。
		response.OKWithMessage(c, softWarningText(ws), fields)
		return
	}
	response.OK(c, fields)
}

// softWarningText 锁死守卫软提示消息（options 收窄/required 加严——在途计数）。
func softWarningText(ws []ticketsvc.FieldSoftWarning) string {
	parts := make([]string, 0, len(ws))
	for _, w := range ws {
		if w.InFlight > 0 {
			parts = append(parts, fmt.Sprintf("%s：%s（在途 %d 单）", w.Field, w.Reason, w.InFlight))
		} else {
			parts = append(parts, w.Field+"："+w.Reason)
		}
	}
	return "已保存（软提示）：" + strings.Join(parts, "；")
}

// CreateTicketTemplate POST /api/v1/ticket-templates
//
//	@Summary	新建工单模板
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req	body	model.CreateTicketTemplateRequest	true	"模板定义"
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/ticket-templates [post]
func (h *TicketHandler) CreateTicketTemplate(c *gin.Context) {
	var req model.CreateTicketTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	t, err := h.ticketService.CreateTicketTemplate(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, t)
}

// UpdateTicketTemplate POST /api/v1/ticket-templates/update
//
//	@Summary	更新工单模板（patch；code/type/org 不可改）
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req		body	model.UpdateTicketTemplateRequest	true	"更新内容"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-templates/update [post]
func (h *TicketHandler) UpdateTicketTemplate(c *gin.Context) {
	// W1（BK-18 整改）：POST /ticket-templates/update——req.Code 入 body
	var req model.UpdateTicketTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	t, err := h.ticketService.UpdateTicketTemplate(c.Request.Context(), req.Code, &req)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, t)
}

// DeleteTicketTemplate POST /api/v1/ticket-templates/delete
//
//	@Summary	删除工单模板
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req		body	model.DeleteByCodeRequest	true	"编码与可选稳定目标条件"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/ticket-templates/delete [post]
func (h *TicketHandler) DeleteTicketTemplate(c *gin.Context) {
	// W1（BK-18 整改）：POST /ticket-templates/delete——code 入 body
	var req model.DeleteByCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "code 必填")
		return
	}
	if err := h.ticketService.DeleteTicketTemplate(c.Request.Context(), req.Code, ticketsvc.ConfigTarget{ID: req.ID, Version: req.Version}); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, nil)
}

// ListAssignmentRules GET /api/v1/assignment-rules（S3a B3-2——管理面）
//
//	@Summary	自动分派规则列表
//	@Tags		ticket
//	@Produce	json
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/assignment-rules [get]
func (h *TicketHandler) ListAssignmentRules(c *gin.Context) {
	rules, err := h.dispatchService.ListRules(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"rules": rules})
}

// CreateAssignmentRule POST /api/v1/assignment-rules
//
//	@Summary	建自动分派规则（target_user 须属 target_org——决议③写侧校验）
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.CreateAssignmentRuleRequest	true	"规则"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/assignment-rules [post]
func (h *TicketHandler) CreateAssignmentRule(c *gin.Context) {
	var req model.CreateAssignmentRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	rule, err := h.dispatchService.CreateRule(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, rule)
}

// DeleteAssignmentRule POST /api/v1/assignment-rules/delete
//
//	@Summary	删自动分派规则
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.AssignmentRuleIDRequest	true	"规则 ID"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/assignment-rules/delete [post]
func (h *TicketHandler) DeleteAssignmentRule(c *gin.Context) {
	var req model.AssignmentRuleIDRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.dispatchService.DeleteRule(c.Request.Context(), req.ID); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, nil)
}

// UpdateAssignmentRuleEnabled POST /api/v1/assignment-rules/enabled
//
//	@Summary	启停自动分派规则
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.UpdateAssignmentRuleEnabledRequest	true	"启停"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/assignment-rules/enabled [post]
func (h *TicketHandler) UpdateAssignmentRuleEnabled(c *gin.Context) {
	var req model.UpdateAssignmentRuleEnabledRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.dispatchService.UpdateRuleEnabled(c.Request.Context(), req.ID, req.Enabled); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, nil)
}
