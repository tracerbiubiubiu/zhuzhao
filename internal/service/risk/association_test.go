package risk

import (
	"testing"
	"time"

	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func TestRiskAssociationRequiresCurrentAdmission(t *testing.T) {
	req := model.RiskAssociationRequest{OperationID: "synthetic", ID: 1, PeerID: 2}
	// A valid pair and an actor number cannot create an HTTP command purpose.
	got, err := new(Service).Associate(t.Context(), req, 1, middleware.ReadCredential{})
	if got != nil || err != errcode.ErrNoPermission {
		t.Fatalf("missing admission: receipt=%v err=%v", got, err)
	}
}

func TestAssociationSessionAtDecision(t *testing.T) {
	at := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	epoch := int64(3)
	purpose := middleware.IAMRequestPurpose{UserID: 9, SessionEpoch: &epoch}
	signed := middleware.ReadCredential{UserID: 9, Epoch: 3, JTI: "synthetic", ExpiresAt: at}
	if !associationSessionValidAt(purpose, signed, at.Add(-time.Microsecond)) {
		t.Fatal("valid before expiry")
	}
	for _, decision := range []time.Time{at, at.Add(time.Microsecond)} {
		if associationSessionValidAt(purpose, signed, decision) {
			t.Fatal("accepted at or after signed expiry")
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*middleware.ReadCredential)
	}{
		{"wrong user", func(c *middleware.ReadCredential) { c.UserID++ }},
		{"wrong epoch", func(c *middleware.ReadCredential) { c.Epoch++ }},
		{"missing JTI", func(c *middleware.ReadCredential) { c.JTI = "" }},
		{"missing expiry", func(c *middleware.ReadCredential) { c.ExpiresAt = time.Time{} }},
	} {
		other := signed
		tc.change(&other)
		if associationSessionValidAt(purpose, other, at.Add(-time.Second)) {
			t.Errorf("accepted %s", tc.name)
		}
	}
}
