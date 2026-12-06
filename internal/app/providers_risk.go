package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tracerbiubiubiu/zhuzhao/internal/app/riskworkflow"
	"github.com/tracerbiubiubiu/zhuzhao/internal/config"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	pkgstorage "github.com/tracerbiubiubiu/zhuzhao/internal/pkg/storage"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/risk"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/riskdispatch"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/riskreminder"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/ticket"
)

type riskProviders struct {
	service  *risk.Service
	handler  *handler.RiskHandler
	dispatch *handler.RiskDispatchHandler
	workflow *handler.RiskWorkflowHandler
}

func provideRisk(cfg *config.Config, pool *pgxpool.Pool, logger *slog.Logger, ticketService *ticket.Service,
	ticketRepo *repository.TicketRepo, storageStore *pkgstorage.ConfigStore, riskRecorder *riskreminder.Service) (riskProviders, error) {
	// Phase 6 B2 第 6 项（D08/D09）风险登记与核实域（写主 service/risk；
	// L1 经 000089 菜单绑定，L2/L3 与 C04 守卫在域内）
	dispatchTickets := riskDispatchTicketPorts{service: ticketService, repo: ticketRepo, pool: pool, reminder: riskRecorder, remediation: cfg.RiskRemediationEnabled}
	riskService := risk.NewServiceWithTicketViews(pool, logger, dispatchTickets)
	riskAssetDirectory, err := cfg.RiskAssetDirectory.Client()
	if err != nil {
		return riskProviders{}, err
	}
	riskHandler := handler.NewRiskHandler(riskService, riskAssetDirectory)
	riskDispatch := riskdispatch.NewDispatcher(riskdispatch.DispatcherDeps{
		DB: pool, Tx: riskService, Authorizer: riskService, Facts: riskService, Commit: riskService,
		Tickets: dispatchTickets, TicketViews: dispatchTickets, Owners: riskDispatchOwnerDirectory{},
		Definitions: dispatchTickets,
	})
	var assignment *riskworkflow.AssignmentService
	if riskRecorder != nil {
		assignment = riskworkflow.NewAssignmentService(pool, ticketService, riskworkflow.AssignmentDependencies{
			Clock: time.Now, RecordAssignment: riskRecorder.RecordConfiguredAssignment, RecordAcceptance: riskRecorder.RecordConfiguredAcceptance,
		})
	}
	profile := cfg.Notification.HTTPMock.Profile
	riskWorkflow := riskWorkflowPorts{
		ReceiptService: riskworkflow.NewReceiptService(pool, ticketService),
		pool:           pool, tickets: ticketService, storage: storageStore, enabled: cfg.RiskRemediationEnabled,
		assignment: assignment,
		reviewNotice: func(ctx context.Context, tx pgx.Tx, notice riskworkflow.ReviewNotice) error {
			return service.RecordReviewNotice(ctx, tx, pool, repository.MessageDeliverySource(notice), profile)
		},
	}

	return riskProviders{
		service:  riskService,
		handler:  riskHandler,
		dispatch: handler.NewRiskDispatchHandler(riskDispatch, riskDispatchDeptRead{pool: pool, tickets: ticketService}, riskWorkflow.canWrite),
		workflow: handler.NewRiskWorkflowHandler(riskWorkflow),
	}, nil
}
