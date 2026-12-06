package b3_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/taskrunner"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
)

func TestB3ActionsRequireDurableAdmission(t *testing.T) {
	ctx := context.Background()
	var p *service.TaskActionPolicy
	for _, action := range []string{"ticket.evidence.report.generate", "activelist.document.update", "activelist.document.get"} {
		t.Run(action, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/jobs/test-job" {
					http.NotFound(w, r)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]string{"job_id": "test-job", "action_id": action}})
			}))
			defer server.Close()
			svc := service.NewTaskrunnerService(taskrunner.New(taskrunner.Config{BaseURL: server.URL}), nil)
			_, err := svc.Trigger(ctx, "test-job", "", "")
			require.ErrorIs(t, err, errcode.ErrForbidden)
			body, err := json.Marshal(map[string]string{"action_id": action})
			require.NoError(t, err)
			_, err = svc.CreateJob(ctx, body, "")
			require.ErrorIs(t, err, errcode.ErrForbidden)
			_, err = p.AuthorizeCallback(ctx, "test-task", action, nil)
			require.ErrorIs(t, err, errcode.ErrForbidden)
		})
	}
}
