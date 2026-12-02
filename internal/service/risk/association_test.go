package risk

import (
	"testing"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func TestRiskAssociationRequiresCurrentAdmission(t *testing.T) {
	req := model.RiskAssociationRequest{OperationID: "synthetic", ID: 1, PeerID: 2}
	// A valid pair and an actor number cannot create an HTTP command purpose.
	got, err := new(Service).Associate(t.Context(), req, 1)
	if got != nil || err != errcode.ErrNoPermission {
		t.Fatalf("missing admission: receipt=%v err=%v", got, err)
	}
}
