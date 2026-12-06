package app

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"github.com/tracerbiubiubiu/zhuzhao-utils/jwt"

	"github.com/tracerbiubiubiu/zhuzhao/internal/config"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/audit"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
)

func provideJWTManager(cfg config.JWTConfig) *jwt.Manager {
	return jwt.NewManager(jwt.Config{
		Secret:    cfg.Secret,
		AccessTTL: cfg.AccessTTL,
	})
}

// providePolicyEvalWriter 判定日志 L2 writer（B11①，03-audit-l2 §2；参数零值走默认）。
func providePolicyEvalWriter(cfg config.AuditConfig, rdb *goredis.Client,
	repo *repository.AuditLogRepo, logger *slog.Logger) *audit.PolicyEvalWriter {
	return audit.NewPolicyEvalWriter(audit.PolicyEvalConfig{
		BufferSize:    cfg.PolicyEval.BufferSize,
		BatchSize:     cfg.PolicyEval.BatchSize,
		FlushInterval: cfg.PolicyEval.FlushInterval,
		RedisKey:      cfg.PolicyEval.RedisKey,
	}, rdb, repo, logger)
}

// provideRegistry 建 Registry 并挂判定埋点（B11①：registry.Authorize 每次判定 →
// writer.Write 非阻塞入队；SetEvalHook 后注册的资源自动纳入）。
func provideRegistry(w *audit.PolicyEvalWriter) resource.Registry {
	reg := resource.NewRegistry()
	reg.SetEvalHook(func(ctx context.Context, e resource.EvalEntry) {
		w.Write(audit.PolicyEvalEntry{
			ActorID:      e.ActorID,
			ActorRoles:   e.ActorRoles,
			ResourceType: e.ResourceType,
			ResourceID:   e.ResourceID,
			Action:       e.Action,
			Result:       e.Result,
			Reason:       e.Reason,
			TraceID:      e.TraceID,
		})
	})
	return reg
}

func provideAuthHandler(cfg *config.Config, userRepo *repository.UserRepo, manager *jwt.Manager,
	client *goredis.Client, auditService *service.AuditService) *handler.AuthHandler {
	captchaSvc := service.NewCaptchaService(client, cfg.CaptchaEnabled, parseDuration(cfg.CaptchaTTL))
	authService := service.NewAuthService(userRepo, manager, client, provideRedisScripts(client), auditService, cfg.JWT, captchaSvc)
	return handler.NewAuthHandler(authService, cfg.Storage.FileCookieSecure)
}
