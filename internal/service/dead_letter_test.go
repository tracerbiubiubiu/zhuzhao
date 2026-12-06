package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/webhook"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

type deadLetterConfigs struct {
	*repository.NotificationRepo
	channels []*model.NotificationConfig
}

func (r deadLetterConfigs) ListEnabled(context.Context) ([]*model.NotificationConfig, error) {
	return r.channels, nil
}

type deadLetterTransport struct{}

func (deadLetterTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "failed.example" {
		return nil, errors.New("secret-in-transport-error")
	}
	return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}}, nil
}
func TestDeadLetterAlerts(t *testing.T) {
	failed := &model.NotificationConfig{ID: 1, Channel: "webhook", WebhookURL: "https://failed.example/?token=sample-secret"}
	ok := &model.NotificationConfig{ID: 2, Channel: "webhook", WebhookURL: "https://ok.example"}
	for _, tc := range []struct {
		name    string
		configs []*model.NotificationConfig
		ids     []int64
		missing bool
	}{
		{"empty", nil, nil, true}, {"all failed", []*model.NotificationConfig{failed}, []int64{7, 8}, true}, {"mixed", []*model.NotificationConfig{failed, ok}, []int64{7}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			var got []int64
			svc := NewNotificationService(deadLetterConfigs{channels: tc.configs}, webhook.NewWithClient(&http.Client{Transport: deadLetterTransport{}}), slog.New(slog.NewTextHandler(&logs, nil)))
			svc.SetDeadLetterMaintainers(tc.ids, func(_ context.Context, row *model.NotificationRow) error {
				got = append(got, row.RecipientID)
				require.Equal(t, "ops", row.BizType)
				require.NotContains(t, row.Title, "sensitive")
				return nil
			})
			require.NoError(t, svc.NotifyDeadLetter(context.Background(), &model.DeadLetterNotifyPayload{TaskID: "t1", Action: "sync", Attempts: 3, Error: "sensitive"}))
			require.Equal(t, tc.ids, got)
			log := logs.String()
			for _, secret := range []string{"sample-secret", "failed.example", "secret-in-transport-error", "sensitive"} {
				require.NotContains(t, log, secret)
			}
			if tc.missing {
				for _, field := range []string{"task_id=t1", "action=sync", "attempts=3", "webhook unavailable"} {
					require.Contains(t, log, field)
				}
			} else {
				require.NotContains(t, log, "webhook unavailable")
			}
			if len(tc.ids) == 0 {
				require.Contains(t, log, "no maintainers")
			}
		})
	}
}

func TestDeadLetterWithoutInboxWriter(t *testing.T) {
	var logs bytes.Buffer
	svc := NewNotificationService(deadLetterConfigs{channels: []*model.NotificationConfig{{ID: 1, Channel: "webhook", WebhookURL: "https://ok.example"}}}, webhook.NewWithClient(&http.Client{Transport: deadLetterTransport{}}), slog.New(slog.NewTextHandler(&logs, nil)))
	svc.SetDeadLetterMaintainers([]int64{7}, nil)
	require.NoError(t, svc.NotifyDeadLetter(t.Context(), &model.DeadLetterNotifyPayload{TaskID: "synthetic"}))
	require.Contains(t, logs.String(), "level=WARN")
	require.Contains(t, logs.String(), "webhook sent")
}
