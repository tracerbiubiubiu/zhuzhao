package app

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tracerbiubiubiu/zhuzhao/internal/config"
	"github.com/tracerbiubiubiu/zhuzhao/internal/gateway"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/jobs"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/taskrunner"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/internal/router"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
)

// provideJobsRegistry 预置动作注册表 + 装配期注册内置动作（E-③：audit_archive / B11②）。
func provideJobsRegistry(repo *repository.AuditLogRepo, cfg config.AuditConfig, logger *slog.Logger) *jobs.Registry {
	reg := jobs.NewRegistry()
	reg.Register("audit_archive", service.NewAuditArchiveJob(repo,
		cfg.Archive.RetentionDays, cfg.Archive.BatchRows, cfg.Archive.OutDir,
		cfg.Archive.FileRetentionDays, logger),
		// S4 B4-1：动作元数据（GET /jobs/actions 出站——name/描述；kind/owner_service
		// 多执行端预留恒 handler/zhuzhao；params_schema 未声明=null 前端降级 JSON 模式）
		jobs.ActionMeta{
			Name:         "审计归档",
			Description:  "按保留期导出审计日志/判定日志到 JSONL 并删行（单批有界，可重入）",
			Kind:         "handler",
			OwnerService: "zhuzhao",
		})
	return reg
}

// provideTaskrunnerClient zhuzhao → taskrunner 出站 client（E-④；aksk 签名）。
// BaseURL 未配置时返回 nil client（服务层方法将返回不可达错误，应用其余功能不受影响）。
func provideTaskrunnerClient(cfg config.TaskrunnerConfig) *taskrunner.Client {
	if cfg.BaseURL == "" {
		return nil
	}
	return taskrunner.New(taskrunner.Config{
		BaseURL: cfg.BaseURL, AK: cfg.AK, SK: []byte(cfg.SK), Timeout: cfg.Timeout,
	})
}

// provideTaskrunnerHandler 任务管理端点（E-④；selfBaseURL 供缺省 callback 拼接）。
func provideTaskrunnerHandler(svc *service.TaskrunnerService, cfg config.TaskrunnerConfig, jobsReg *jobs.Registry) *handler.TaskrunnerHandler {
	return handler.NewTaskrunnerHandler(svc, cfg.SelfBaseURL, jobsReg)
}

// provideJobsCallbackService 回调编排服务（E-②；jobs_handler 薄化的分层修复）。
func provideJobsCallbackService(reg *jobs.Registry, repo *repository.JobSubmissionRepo, logger *slog.Logger) *service.JobsCallbackService {
	return service.NewJobsCallbackService(reg, repo, logger)
}

func provideOpsHandler(pool *pgxpool.Pool, gatewayRegistry *gateway.Registry, routes func() gin.RoutesInfo) (*handler.OpsHandler, *repository.PanicRepo) {
	panicRepo := repository.NewPanicRepo(pool)
	opsHandler := handler.NewOpsHandler(
		func(ctx context.Context, page, pageSize int) (any, int64, error) {
			return panicRepo.List(ctx, page, pageSize) // 适配桥（app 层可引 repo 具体类型）
		}, func(ctx context.Context) []string {
			bound, err := router.LoadBoundAPIs(ctx, pool)
			if err != nil {
				return []string{"[error] 绑定集查询失败: " + err.Error()}
			}
			var prefixes []string
			if gatewayRegistry != nil {
				prefixes = gatewayRegistry.Prefixes
			}
			gaps := router.AuditRouteCatalog(routes(), bound, prefixes)
			out := make([]string, 0, len(gaps))
			for _, g := range gaps {
				out = append(out, g.String())
			}
			return out
		})
	return opsHandler, panicRepo
}
