package handler

import (
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/tracerbiubiubiu/zhuzhao-utils/response"

	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
)

// AuthHandler 认证处理器
type AuthHandler struct {
	authService *service.AuthService
	// fileCookieSecure 文件通道 cookie Secure 属性（A.11「生产 Secure」——
	// storage.file_cookie_secure 配置注入，S5 评审 P2-4）
	fileCookieSecure bool
}

func NewAuthHandler(authService *service.AuthService, fileCookieSecure bool) *AuthHandler {
	return &AuthHandler{authService: authService, fileCookieSecure: fileCookieSecure}
}

// Login 登录
//
//	@Summary	用户登录
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.LoginRequest	true	"登录请求"
//	@Success	200		{object}	response.Response	"登录成功，返回 Token 对"
//	@Router		/api/v1/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, errcode.ErrInvalidParams.Message)
		return
	}

	pair, err := h.authService.Login(c.Request.Context(), &req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	// A.11 文件通道旁路凭证（B5-2-2 形态 B：值=access JWT，登出/吊销联动即失效）
	middleware.SetFileSessionCookie(c, pair.AccessToken, pair.ExpiresIn, h.fileCookieSecure)
	response.OK(c, pair)
}

// Refresh 刷新 Token
//
//	@Summary	刷新 Token
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.RefreshRequest	true	"刷新请求"
//	@Success	200		{object}	response.Response	"刷新成功"
//	@Router		/api/v1/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req model.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, errcode.ErrInvalidParams.Message)
		return
	}

	pair, err := h.authService.Refresh(c.Request.Context(), req.RefreshToken, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	middleware.SetFileSessionCookie(c, pair.AccessToken, pair.ExpiresIn, h.fileCookieSecure)
	response.OK(c, pair)
}

// Logout 登出
//
//	@Summary	用户登出
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.LogoutRequest	true	"登出请求"
//	@Success	200		{object}	response.Response	"登出成功"
//	@Router		/api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		response.Unauthorized(c, errcode.ErrUnauthorized.Message)
		return
	}

	var req model.LogoutRequest
	// B4-1：body 非法 JSON 显式 400（原忽略错误 → DeviceID 缺省删 default 设备的 RT）
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, errcode.ErrInvalidParams.Message)
		return
	}

	token := extractBearer(auth)
	if token == "" {
		response.Unauthorized(c, errcode.ErrUnauthorized.Message)
		return
	}

	if err := h.authService.Logout(c.Request.Context(), token, req.DeviceID); err != nil {
		writeAuthError(c, err)
		return
	}
	middleware.ClearFileSessionCookie(c, h.fileCookieSecure)
	response.OK(c, nil)
}

// UpdatePassword 修改密码
//
//	@Summary	修改密码
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		request	body		model.UpdatePasswordRequest	true	"修改密码请求"
//	@Success	200		{object}	response.Response			"修改成功"
//	@Router		/api/v1/auth/password/update [post]
func (h *AuthHandler) UpdatePassword(c *gin.Context) {
	var req model.UpdatePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, errcode.ErrInvalidParams.Message)
		return
	}
	accessToken := extractBearer(c.GetHeader("Authorization"))
	pair, res, err := h.authService.UpdatePassword(c.Request.Context(), c.GetInt64("userID"), req.OldPassword, req.NewPassword, accessToken, req.DeviceID, c.GetHeader("X-Operation-ID"))
	// C05：回填操作核查头（F021——同 K 重投只给核查状态，不重放 TokenPair；
	// pending 表示密码已提交、会话恢复待同步，UI 不得显示“没有修改”）
	if res != nil {
		c.Header("X-Operation-ID", res.OperationID)
		c.Header("X-Operation-Status", res.Status)
	}
	if err != nil {
		writeAuthError(c, err)
		return
	}
	if pair == nil {
		// 同 K 重投：明确「操作已存在/结果待核查」，不给原成功 DTO 形态
		response.OK(c, nil)
		return
	}
	// 密码修改换发新 token 对——文件 cookie 随旧 access 同步清除后重签
	middleware.SetFileSessionCookie(c, pair.AccessToken, pair.ExpiresIn, h.fileCookieSecure)
	response.OK(c, pair)
}

func writeAuthError(c *gin.Context, err error) {
	var biz *errcode.Error
	if !errors.As(err, &biz) {
		// 可观测性（§3-13①，2026-10-15 对齐 writeServiceError 口径）：登录/刷新链路
		// 的未分类错误（DB/Redis 故障裸 err 上抛）此前只回通用文案不落日志，500 事后
		// 无法按 request_id 溯源
		slog.Error("unclassified auth error",
			"request_id", c.GetString("request_id"),
			"path", c.FullPath(), "err", err)
		response.InternalError(c, errcode.ErrInternal.Message)
		return
	}
	switch biz.Code {
	case errcode.ErrInvalidParams.Code:
		response.BadRequest(c, biz.Message)
	case errcode.ErrInvalidCredentials.Code, errcode.ErrRefreshTokenInvalid.Code, errcode.ErrTokenInvalid.Code,
		errcode.ErrPasswordChanged.Code, errcode.ErrRefreshTokenReplayed.Code:
		response.UnauthorizedError(c, biz)
	case errcode.ErrAccountLocked.Code:
		response.TooManyRequests(c, biz)
	case errcode.ErrServiceUnavailable.Code:
		response.ServiceUnavailable(c)
	case errcode.ErrUserNotFound.Code:
		// B4-1：用户在 AT 签发后被删（可达性低）——404 而非 500
		response.NotFound(c, biz.Message)
	default:
		response.InternalError(c, biz.Message)
	}
}

func extractBearer(auth string) string {
	const prefix = "Bearer "
	if len(auth) > len(prefix) && auth[:len(prefix)] == prefix {
		return auth[len(prefix):]
	}
	return ""
}

// Captcha
//
//	@Summary		登录验证码（enabled=false 时仅返回开关态——前端据此显隐插槽）
//	@Tags			auth
//	@Produce		json
//	@Success		200 {object} response.Response
//	@Router			/api/v1/auth/captcha [get]
func (h *AuthHandler) Captcha(c *gin.Context) {
	resp, err := h.authService.Captcha(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}
