package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tracerbiubiubiu/zhuzhao-utils/response"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
)

// Associations lists peers visible from the requested risk.
// @Summary 读取当前可见的疑似同一风险
// @Tags risk
// @Produce json
// @Param id path string true "风险 ID（十进制字符串）"
// @Param page query int false "页码"
// @Param page_size query int false "每页条数（1..100）"
// @Success 200 {object} response.Response{data=model.RiskAssociationList}
// @Failure 400 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Router /api/v1/risk-items/{id}/associations [get]
func (h *RiskHandler) Associations(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "id 不合法")
		return
	}
	page, size := pageOf(c)
	res, err := h.svc.Associations(c.Request.Context(), id, riskActor(c), page, size)
	if err != nil {
		writeRiskError(c, err)
		return
	}
	response.OK(c, res)
}

// Associate marks an unordered pair as suspected to represent the same risk.
// @Summary 人工标记跨来源、跨指纹的疑似同一风险
// @Tags risk
// @Accept json
// @Produce json
// @Param req body model.RiskAssociationRequest true "两端风险 ID 和操作号"
// @Success 200 {object} response.Response{data=model.RiskReceipt}
// @Failure 400 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 409 {object} response.Response
// @Router /api/v1/risk-items/associate [post]
func (h *RiskHandler) Associate(c *gin.Context) {
	var req model.RiskAssociationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "操作号或风险 ID 不合法")
		return
	}
	session, _ := middleware.AuthenticatedReadCredential(c)
	res, err := h.svc.Associate(c.Request.Context(), req, riskActor(c), session)
	if err != nil {
		writeRiskError(c, err)
		return
	}
	response.OK(c, res)
}
