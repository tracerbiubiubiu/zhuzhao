package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tracerbiubiubiu/zhuzhao-utils/response"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
)

// ListComments GET /api/v1/tickets/:id/comments
//
//	@Summary	工单回复列表
//	@Tags		ticket
//	@Produce	json
//	@Param		id	path		int	true	"工单 ID"
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/tickets/{id}/comments [get]
func (h *TicketHandler) ListComments(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的工单 ID")
		return
	}
	comments, err := h.ticketService.ListComments(c.Request.Context(), id, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"comments": comments})
}

// CreateComment POST /api/v1/tickets/comments
//
//	@Summary	创建工单回复
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.CreateCommentRequest	true	"创建回复请求"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/comments [post]
func (h *TicketHandler) CreateComment(c *gin.Context) {
	var req model.CreateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	comment, err := h.ticketService.CreateComment(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, comment)
}

// CreateNote POST /api/v1/tickets/notes
//
//	@Summary	创建内部备注
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.CreateNoteRequest	true	"创建备注请求"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/notes [post]
func (h *TicketHandler) CreateNote(c *gin.Context) {
	var req model.CreateNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	comment, err := h.ticketService.CreateNote(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, comment)
}

// ListRelations GET /api/v1/tickets/:id/relations
//
//	@Summary	工单关联列表
//	@Tags		ticket
//	@Produce	json
//	@Param		id	path		int	true	"工单 ID"
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/tickets/{id}/relations [get]
func (h *TicketHandler) ListRelations(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的工单 ID")
		return
	}
	relations, err := h.ticketService.ListRelations(c.Request.Context(), id, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"relations": relations})
}

// CreateRelation POST /api/v1/tickets/relations
//
//	@Summary	建立工单关联
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.CreateRelationRequest	true	"建立关联请求"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/relations [post]
func (h *TicketHandler) CreateRelation(c *gin.Context) {
	var req model.CreateRelationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	rel, err := h.ticketService.CreateRelation(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, rel)
}

// AddCC POST /api/v1/tickets/cc（S10 B10-1 抄送）
//
//	@Summary	添加工单抄送
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.AddTicketCCRequest	true	"添加抄送请求（user_ids 仅本人=自抄送走读可见；含他人=需 update 权）"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/cc [post]
func (h *TicketHandler) AddCC(c *gin.Context) {
	var req model.AddTicketCCRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	rows, err := h.ticketService.AddCC(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"cc": rows})
}

// RemoveCC POST /api/v1/tickets/cc/remove
//
//	@Summary	移除工单抄送
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.RemoveTicketCCRequest	true	"移除抄送请求（本人自摘走读可见；摘他人需 update 权）"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/cc/remove [post]
func (h *TicketHandler) RemoveCC(c *gin.Context) {
	var req model.RemoveTicketCCRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.ticketService.RemoveCC(c.Request.Context(), &req, c.GetInt64("userID")); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, nil)
}

// ListCC GET /api/v1/tickets/:id/cc
//
//	@Summary	工单抄送列表
//	@Tags		ticket
//	@Produce	json
//	@Param		id	path	int	true	"工单 ID"
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/tickets/{id}/cc [get]
func (h *TicketHandler) ListCC(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的工单 ID")
		return
	}
	rows, err := h.ticketService.ListCC(c.Request.Context(), id, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"cc": rows})
}

// AddTags POST /api/v1/tickets/tags（S10 B10-2 标签）
//
//	@Summary	添加工单标签
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.AddTicketTagsRequest	true	"添加标签请求（读可见面协作动作——默认共享；单次 ≤20 个/单个 ≤50 字符）"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/tags [post]
func (h *TicketHandler) AddTags(c *gin.Context) {
	var req model.AddTicketTagsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误（tags ≤20 个，单个 ≤50 字符）")
		return
	}
	rows, err := h.ticketService.AddTags(c.Request.Context(), &req, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"tags": rows})
}

// RemoveTag POST /api/v1/tickets/tags/remove
//
//	@Summary	移除工单标签
//	@Tags		ticket
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.RemoveTicketTagRequest	true	"移除标签请求（自摘=读可见；摘他人挂的=update 权）"
//	@Success	200		{object}	response.Response
//	@Router		/api/v1/tickets/tags/remove [post]
func (h *TicketHandler) RemoveTag(c *gin.Context) {
	var req model.RemoveTicketTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.ticketService.RemoveTag(c.Request.Context(), &req, c.GetInt64("userID")); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, nil)
}

// ListTags GET /api/v1/tickets/:id/tags
//
//	@Summary	工单标签列表
//	@Tags		ticket
//	@Produce	json
//	@Param		id	path	int	true	"工单 ID"
//	@Success	200	{object}	response.Response
//	@Router		/api/v1/tickets/{id}/tags [get]
func (h *TicketHandler) ListTags(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的工单 ID")
		return
	}
	rows, err := h.ticketService.ListTags(c.Request.Context(), id, c.GetInt64("userID"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"tags": rows})
}
