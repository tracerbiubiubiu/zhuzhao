package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/webhook"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

type notificationRepository interface {
	List(context.Context, int, int, string) ([]*model.NotificationConfig, int64, error)
	Create(context.Context, *model.NotificationConfig) error
	Update(context.Context, *model.NotificationConfig) error
	DeleteByCode(context.Context, string) (int64, error)
	ListEnabled(context.Context) ([]*model.NotificationConfig, error)
}

// NotificationService P4-2 通知通道：配置管理（管理 API 面）+ 事件分发
// （死信告警等——webhook 优先，渠道接口配置化）。分发尽力而为：单渠道失败
// 记日志不阻塞调用方（告警链路自身不得成为新的故障源）。
type NotificationService struct {
	repo         notificationRepository
	maintainers  []int64
	insertNotice func(context.Context, *model.NotificationRow) error
	logger       *slog.Logger
	webhook      *webhook.Client
}

func NewNotificationService(repo notificationRepository, hook *webhook.Client, logger *slog.Logger) *NotificationService {
	return &NotificationService{repo: repo, logger: logger, webhook: hook}
}

// SetDeadLetterMaintainers wires the existing inbox writer at application startup.
func (s *NotificationService) SetDeadLetterMaintainers(ids []int64, insert func(context.Context, *model.NotificationRow) error) {
	s.maintainers = ids
	s.insertNotice = insert
}

// ---- 配置管理 ----

func (s *NotificationService) List(ctx context.Context, page, pageSize int, codeLike string) (*model.NotificationConfigListResponse, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.List(ctx, page, pageSize, codeLike)
	if err != nil {
		// 错误留痕纪律（standards §3-13）：500 类返回必须在源头落底层 err
		s.logger.Error("notification list failed", "err", err)
		return nil, errcode.ErrInternal
	}
	return &model.NotificationConfigListResponse{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *NotificationService) Create(ctx context.Context, in *model.NotificationConfig) error {
	in.Channel = strings.TrimSpace(in.Channel)
	if in.Channel == "" {
		in.Channel = "webhook"
	}
	if in.Channel != "webhook" {
		return errcode.ErrNotificationChannelNotSupport
	}
	if err := webhook.ValidateURL(in.WebhookURL); err != nil {
		return errcode.New(errcode.ErrInvalidParams.Code, "webhook_url 非法（须 http(s) 且不在元地址黑名单）")
	}
	if err := s.repo.Create(ctx, in); err != nil {
		if errors.Is(err, repository.ErrNotificationDupCode) {
			return errcode.ErrNotificationCodeExists
		}
		s.logger.Error("notification create", "err", err)
		return errcode.ErrInternal
	}
	return nil
}

func (s *NotificationService) Update(ctx context.Context, in *model.NotificationConfig) error {
	if in.Channel != "" && in.Channel != "webhook" {
		return errcode.ErrNotificationChannelNotSupport
	}
	// 审计修复（2026-09-30 P2）：Update 原零校验（非法 URL 分发时才失败，死通道静默）
	if err := webhook.ValidateURL(in.WebhookURL); err != nil {
		return errcode.New(errcode.ErrInvalidParams.Code, "webhook_url 非法（须 http(s) 且不在元地址黑名单）")
	}
	if in.Channel == "" {
		in.Channel = "webhook"
	}
	if err := s.repo.Update(ctx, in); err != nil {
		if errors.Is(err, repository.ErrNotificationNotFound) {
			return errcode.ErrNotificationConfigNotFound
		}
		s.logger.Error("notification update", "err", err)
		return errcode.ErrInternal
	}
	return nil
}

func (s *NotificationService) Delete(ctx context.Context, code string) (int64, error) {
	id, err := s.repo.DeleteByCode(ctx, code)
	if err != nil {
		if errors.Is(err, repository.ErrNotificationNotFound) {
			return 0, errcode.ErrNotificationConfigNotFound
		}
		s.logger.Error("notification delete", "err", err)
		return 0, errcode.ErrInternal
	}
	return id, nil
}

// ---- 事件分发 ----

// notifyEnvelope webhook 载荷（渠道无关事件信封——渠道侧按需适配字段）
type notifyEnvelope struct {
	Event     string                         `json:"event"`
	Timestamp string                         `json:"timestamp"`
	Data      *model.DeadLetterNotifyPayload `json:"data"`
}

// NotifyDeadLetter 死信告警分发（taskrunner 经 /internal/notify/dead-letter 投递）：
// 已受理的死信同步提醒维护人，webhook 无可用投递时记录原因。
func (s *NotificationService) NotifyDeadLetter(ctx context.Context, p *model.DeadLetterNotifyPayload) error {
	log := s.logger.With("task_id", p.TaskID, "action", p.Action, "attempts", p.Attempts)
	if len(s.maintainers) == 0 {
		log.Warn("dead-letter notify: no maintainers configured")
	}
	configs, err := s.repo.ListEnabled(ctx)
	if err != nil {
		log.Error("dead-letter notify: list configs failed")
		return errcode.ErrInternal
	}
	for _, id := range s.maintainers {
		if s.insertNotice == nil {
			log.Warn("dead-letter notify: inbox writer unavailable")
			break
		}
		row := &model.NotificationRow{RecipientID: id, BizType: "ops", Title: "任务进入死信，请查看任务记录", Link: "/tasks"}
		if err := s.insertNotice(ctx, row); err != nil {
			log.Error("dead-letter notify: inbox insert failed", "recipient", id)
		}
	}
	env := notifyEnvelope{Event: "dead_letter", Timestamp: time.Now().Format(time.RFC3339), Data: p}
	body, _ := json.Marshal(env)
	attempted, delivered := 0, 0
	for _, c := range configs {
		if c.Channel != "webhook" {
			continue
		}
		attempted++
		if err := s.webhook.Post(ctx, c.WebhookURL, body); err != nil {
			// Transport errors can include the complete credential-bearing URL.
			log.Error("dead-letter notify: webhook failed", "channel_id", c.ID)
			continue
		}
		delivered++
		log.Info("dead-letter notify: webhook sent", "channel_id", c.ID)
	}
	if attempted == 0 {
		log.Warn("dead-letter notify: webhook unavailable", "reason", "no_enabled_webhook")
	} else if delivered == 0 {
		log.Error("dead-letter notify: webhook unavailable", "reason", "all_failed", "channels", attempted)
	}
	return nil
}
