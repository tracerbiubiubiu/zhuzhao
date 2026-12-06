package ticket

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func TestOrdinaryPatchPreservesManagedField(t *testing.T) {
	fields := []*model.TicketTypeField{
		{FieldKey: "owner_ref", FieldType: "input", FieldMeta: json.RawMessage(`{"write_authority":"domain","visible_when":"show == 1"}`)},
		{FieldKey: "show", FieldType: "number"},
	}
	base := json.RawMessage(`{"owner_ref":"bound","show":1}`)
	for _, patch := range []string{`{"owner_ref":"replace"}`, `{"owner_ref":null}`, `{"owner_ref":"bound"}`, `{"show":0}`} {
		merged, err := mergeCustomData(base, []byte(patch))
		require.NoError(t, err)
		got, err := (&Service{}).validateOrdinaryData(t.Context(), nil, "incident", fields, base, merged, []byte(patch))
		if patch == `{"show":0}` {
			require.NoError(t, err)
			require.JSONEq(t, `{"owner_ref":"bound","show":0}`, string(got))
		} else {
			require.ErrorIs(t, err, errcode.ErrNoPermission)
		}
	}
}
