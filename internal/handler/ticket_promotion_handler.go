package handler

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tracerbiubiubiu/zhuzhao-utils/response"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// ExportTicketPromotion exports explicitly selected published configuration.
//
//	@Summary	导出已发布工单配置
//	@Tags		ticket-admin
//	@Produce	json
//	@Param		type		query	[]string	true	"类型编码"	collectionFormat(multi)
//	@Param		template	query	[]string	false	"模板编码"	collectionFormat(multi)
//	@Success	200	{object}	response.Response{data=model.PromotionBundle}
//	@Router		/api/v1/ticket-types/config-promotion/export [get]
func (h *TicketHandler) ExportTicketPromotion(c *gin.Context) {
	result, err := h.ticketService.InspectPromotion(c.Request.Context(), c.GetInt64("userID"), c.QueryArray("type"), c.QueryArray("template"), false)
	if err != nil {
		writePromotionError(c, err)
		return
	}
	response.OK(c, result.Bundle)
}

// ReviewTicketPromotion reads formal configuration including stopped types.
//
//	@Summary	管理回读正式工单配置
//	@Tags		ticket-admin
//	@Produce	json
//	@Param		type		query	[]string	true	"类型编码"	collectionFormat(multi)
//	@Param		template	query	[]string	false	"模板编码"	collectionFormat(multi)
//	@Success	200	{object}	response.Response{data=model.PromotionInspection}
//	@Router		/api/v1/ticket-types/config-promotion/review [get]
func (h *TicketHandler) ReviewTicketPromotion(c *gin.Context) {
	result, err := h.ticketService.InspectPromotion(c.Request.Context(), c.GetInt64("userID"), c.QueryArray("type"), c.QueryArray("template"), true)
	if err != nil {
		writePromotionError(c, err)
		return
	}
	response.OK(c, result)
}

// PlanTicketPromotion compares a portable bundle in a read-only transaction.
//
//	@Summary	只读预览目标工单配置变更
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		req	body	model.PromotionBundle	true	"配置包"
//	@Success	200	{object}	response.Response{data=model.PromotionPlan}
//	@Router		/api/v1/ticket-types/config-promotion/plan [post]
func (h *TicketHandler) PlanTicketPromotion(c *gin.Context) {
	var bundle model.PromotionBundle
	if !bindPromotion(c, &bundle) {
		return
	}
	plan, err := h.ticketService.PreviewPromotion(c.Request.Context(), c.GetInt64("userID"), bundle)
	if err != nil {
		writePromotionError(c, err)
		return
	}
	response.OK(c, plan)
}

// ApplyTicketPromotion confirms an exact plan under current import authority.
//
//	@Summary	确认并导入工单配置
//	@Tags		ticket-admin
//	@Accept		json
//	@Produce	json
//	@Param		Idempotency-Key	header	string	true	"原操作号"
//	@Param		req	body	model.PromotionApplyRequest	true	"确认的目标和计划"
//	@Success	200	{object}	response.Response{data=model.PromotionReceipt}
//	@Router		/api/v1/ticket-types/config-promotion/apply [post]
func (h *TicketHandler) ApplyTicketPromotion(c *gin.Context) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		response.BadRequest(c, "须提交一个原操作号")
		return
	}
	var req model.PromotionApplyRequest
	if !bindPromotion(c, &req) {
		return
	}
	receipt, err := h.ticketService.ApplyPromotion(c.Request.Context(), c.GetInt64("userID"), keys[0], req)
	if err != nil {
		writePromotionError(c, err)
		return
	}
	response.OK(c, receipt)
}

func bindPromotion(c *gin.Context, target any) bool {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, model.TicketPromotionMaxBody)
	defer body.Close()
	if err := jsonv2.UnmarshalRead(body, target, jsonv2.RejectUnknownMembers(true)); err != nil {
		response.BadRequest(c, "配置包不符合格式或大小限制")
		return false
	}
	return true
}

func writePromotionError(c *gin.Context, err error) {
	var business *errcode.Error
	if errors.As(err, &business) {
		writeServiceError(c, business)
		return
	}
	// Storage errors may contain values from a rejected bundle. Keep the
	// ordinary HTTP metadata audit without logging those diagnostics.
	response.InternalError(c, errcode.ErrInternal.Message)
}
