package service

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/webhook"
)

func TestFailedWebhookLogsOnlyChannelMetadata(t *testing.T) {
	var logs bytes.Buffer
	s := NewNotificationService(nil, webhook.New(), slog.New(slog.NewJSONHandler(&logs, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.sendDeadLetter(ctx, &model.NotificationConfig{
		ID: 57, Code: "marker-channel", WebhookURL: "https://marker-user:marker-password@marker-host.invalid/marker-path?key=marker-token",
	}, []byte("{}"), "fixture-task")
	require.Contains(t, logs.String(), "webhook failed")
	require.Contains(t, logs.String(), `"channel_id":57`)
	require.NotContains(t, logs.String(), "marker-")
}
