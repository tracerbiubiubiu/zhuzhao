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
			for _, expected := range []*model.TicketRevision{update.ExpectedRevision, assign.ExpectedRevision, closeReq.ExpectedRevision} {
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

func TestTicketCommandRevisionWire(t *testing.T) {
	for _, raw := range []string{`"3"`, "3", "null", `"01"`, `"0"`, "0", "-1", `"-1"`, "3.0", "3e1", `" 3"`, `"+3"`, `""`, "true", "9223372036854775808"} {
		t.Run(raw, func(t *testing.T) {
			var update model.UpdateTicketRequest
			var assign model.AssignTicketRequest
			var closeReq model.CloseTicketRequest
			for _, req := range []any{&update, &assign, &closeReq} {
				err := json.Unmarshal([]byte(`{"expected_revision":`+raw+`}`), req)
				if raw == "3" || raw == `"3"` || raw == "null" {
					require.NoError(t, err)
				} else {
					require.Error(t, err)
				}
			}
			if raw == "null" {
				require.Nil(t, update.ExpectedRevision)
				require.Nil(t, assign.ExpectedRevision)
				require.Nil(t, closeReq.ExpectedRevision)
			}
			if raw == "3" || raw == `"3"` {
				require.EqualValues(t, 3, *update.ExpectedRevision)
				require.EqualValues(t, 3, *assign.ExpectedRevision)
				require.EqualValues(t, 3, *closeReq.ExpectedRevision)
			}
		})
	}
}
