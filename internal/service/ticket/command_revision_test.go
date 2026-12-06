package ticket

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func TestOptionalTicketCommandRevision(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		stale      bool
	}{
		{"legacy", `{"id":"1"}`, false}, {"current", `{"id":"1","expected_revision":3}`, false}, {"stale", `{"id":"1","expected_revision":2}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var update model.UpdateTicketRequest
			var assign model.AssignTicketRequest
			var closeReq model.CloseTicketRequest
			for _, req := range []any{&update, &assign, &closeReq} {
				require.NoError(t, json.Unmarshal([]byte(tc.body), req))
			}
			for _, expected := range []*int64{update.ExpectedRevision, assign.ExpectedRevision, closeReq.ExpectedRevision} {
				err := checkCommandRevision(&model.Ticket{Revision: 3}, expected)
				if tc.stale {
					require.ErrorIs(t, err, errcode.ErrConcurrentModification)
				} else {
					require.NoError(t, err)
				}
			}
		})
	}
}
