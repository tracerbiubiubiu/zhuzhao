package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/singleton"
)

// AuditLogger 审计日志写入接口（避免直接依赖 repository 包）
type AuditLogger interface {
	Insert(ctx context.Context, log AuditLogEntry) error
}

// AuditLogEntry 审计日志条目
type AuditLogEntry struct {
	UserID      int64
	Username    string
	Method      string
	Path        string
	StatusCode  int
	Duration    int64
	IP          string
	UserAgent   string
	RequestBody string
	// P4-8 响应体摘要（截断 512B——排查「请求成功但响应异常」；skip 前缀为空）
	ResponseSummary string
	RequestID       string // 03 §3.4：与 slog/判定日志/事件/taskrunner 同键关联
	CreatedAt       time.Time
}

// RecordNotificationConfigID attaches the confirmed row identity after a successful write.
func RecordNotificationConfigID(c *gin.Context, id int64) {
	c.Set("notification_config_id", id)
}

// AuditLog 操作日志中间件（同步写入 DB）。
// 风险及参考资产 API 只记操作元数据，审计权限不能代替对象读取权限。
// skipBodyPrefixes：命中前缀的路径跳过 body 捕获（审计行仍写、RequestBody 为空）——
// 批次 B 反代路由（大文件/流式 body，如 /al 导入）与二进制载荷场景使用。
func AuditLog(auditLogger AuditLogger, skipBodyPrefixes ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		// 受保护读取和反代接口在下游处理前就关闭正文捕获，覆盖拒绝及成功响应。
		skipBody := isMetadataOnlyLogRoute(c)
		for _, p := range skipBodyPrefixes {
			if p != "" && strings.HasPrefix(c.Request.URL.Path, p+"/") {
				skipBody = true
				break
			}
		}
		var bodyBytes []byte
		if !skipBody && c.Request.Body != nil {
			bodyBytes, _ = io.ReadAll(c.Request.Body)
			// ReadAll 会耗尽原 Body；用内存副本替换，供后续 handler 再次 BindJSON
			c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		}

		// P4-8 响应摘要捕获：包装 writer 截取前 512B（skip 前缀不包——流式/大响应零成本）
		var capWriter *responseCaptureWriter
		if !skipBody {
			capWriter = &responseCaptureWriter{ResponseWriter: c.Writer, limit: 512}
			c.Writer = capWriter
		}

		// 执行请求
		c.Next()

		// D2-12：先把响应 flush 给客户端再做同步审计写——net/http 在整个
		// 中间件链返回后才真正 flush，若此处不主动 Flush，客户端要等审计
		// INSERT 完成（最长 auditWriteTimeout）才收到响应，DB 抖动时尾延迟放大
		c.Writer.Flush()

		// 同步记录（响应已送达客户端；Shutdown drain 保证进程内审计仍落库）
		entry := AuditLogEntry{
			UserID:          c.GetInt64("userID"),
			Username:        c.GetString("username"),
			Method:          c.Request.Method,
			Path:            operationLogPath(c),
			StatusCode:      c.Writer.Status(),
			Duration:        time.Since(start).Milliseconds(),
			IP:              c.ClientIP(),
			UserAgent:       c.Request.UserAgent(),
			RequestBody:     maskSensitive(bodyBytes),
			ResponseSummary: capWriter.summary(),
			RequestID:       c.GetString("request_id"),
			CreatedAt:       time.Now(),
		}

		// 管理端仅用数据库确认的数字标识定位渠道。原请求及响应正文均不参与。
		if id := c.GetInt64("notification_config_id"); id > 0 {
			entry.RequestBody = fmt.Sprintf(`{"channel_id":"%d"}`, id)
		}

		// F-5 修复：请求 context 随客户端断连而取消，直接用它写库会丢审计
		// （恰恰是"执行删除后立刻断连规避审计"的攻击场景）。改用
		// 所有权上下文 + 独立超时，保证客户端断开不丢审计，失锁后则停止。
		ctx, cancel := context.WithTimeout(singleton.Detach(c.Request.Context()), auditWriteTimeout)
		defer cancel()
		if err := auditLogger.Insert(ctx, entry); err != nil {
			slog.Error("audit log write failed", "request_id", entry.RequestID, "err", err, "path", entry.Path)
		}
	}
}

// auditWriteTimeout 审计写入的独立超时（与请求生命周期解耦）
const auditWriteTimeout = 3 * time.Second

// maxAuditBody 审计请求体入库上限（D2-08）——登录失败等未认证路径同步写
// audit_logs，request_body 无截断上限时可单行灌入超大内容（TEXT 列慢性膨胀 DoS）
const maxAuditBody = 2048

// maskSensitive 敏感字段脱敏（D2-19：递归 + 大小写不敏感 + 非法 JSON 占位）。
// 原实现仅顶层精确匹配：嵌套对象/数组内的 password 不脱敏、Password 大小写
// 绕过、Unmarshal 失败原文入库（form-encoded 等非 JSON body 整段落库）
func maskSensitive(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		// D2-19：非法 JSON 不原文入库——占位记录长度，保留可观测性不放大存储
		return fmt.Sprintf("<binary len=%d>", len(body))
	}
	maskSensitiveMap(m)
	result, _ := json.Marshal(m)
	return truncateAuditBody(string(result))
}

// maskSensitiveMap 递归脱敏 map（含嵌套对象与数组）
func maskSensitiveMap(m map[string]any) {
	sensitiveKeys := []string{"password", "old_password", "new_password", "secret", "token", "webhook_url"}
	for key, val := range m {
		// 27 批 D-7：追加 *_token 后缀匹配（access_token/refresh_token 等）——
		// 当前 auth 组不挂审计故无实效，防未来审计面端点回传凭据明文入库
		if strings.HasSuffix(strings.ToLower(key), "_token") {
			m[key] = "***"
			continue
		}
		for _, sk := range sensitiveKeys {
			if strings.EqualFold(key, sk) {
				m[key] = "***"
				break
			}
		}
		if val == nil {
			continue
		}
		maskSensitiveValue(val)
	}
}

// maskSensitiveValue 遍历 JSON 容器，包括连续多层数组（ECO-B06-F12）。
func maskSensitiveValue(value any) {
	switch typed := value.(type) {
	case map[string]any:
		maskSensitiveMap(typed)
	case []any:
		for _, item := range typed {
			maskSensitiveValue(item)
		}
	}
}

// truncateAuditBody 截断超限审计体（D2-08）
func truncateAuditBody(s string) string {
	if len(s) <= maxAuditBody {
		return s
	}
	return s[:maxAuditBody] + fmt.Sprintf(`...<truncated, total=%d>`, len(s))
}

// responseCaptureWriter 响应体截取包装（实现 gin.ResponseWriter 全接口——嵌入委托；
// Write 双写：下游+截断缓冲）。skip 前缀不启用（导出流式响应零包装成本）。
type responseCaptureWriter struct {
	gin.ResponseWriter
	buf   []byte
	limit int
}

func (w *responseCaptureWriter) Write(b []byte) (int, error) {
	if len(w.buf) < w.limit {
		w.buf = append(w.buf, b...)
		if len(w.buf) > w.limit {
			w.buf = w.buf[:w.limit]
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *responseCaptureWriter) summary() string {
	if w == nil {
		return ""
	}
	return maskSensitive(w.buf)
}
