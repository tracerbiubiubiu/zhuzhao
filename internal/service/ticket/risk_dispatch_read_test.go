package ticket

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func TestRiskDispatchReportGrants(t *testing.T) {
	model, err := os.ReadFile("../../../configs/casbin_model.conf")
	require.NoError(t, err)

	const (
		reader = "department_report_reader"
		report = "/api/v1/risk-items/dispatch-statistics"
		list   = "/api/v1/tickets"
		ticket = "/api/v1/tickets/:id"
		risk   = "/api/v1/risk-items/:id"
	)

	cases := []struct {
		name    string
		read    RiskDispatchReportRead
		granted []string
		denied  bool
	}{
		{"summary only", RiskDispatchReportSummary, []string{report, list}, false},
		{"ordinary configurable role", RiskDispatchReportSummary, []string{report, list, ticket, risk}, false},
		{"risk detail is not a report grant", RiskDispatchReportSummary, []string{list, ticket, risk}, true},
		{"ticket detail is not a list grant", RiskDispatchReportSummary, []string{report, ticket, risk}, true},
		{"ticket detail missing", RiskDispatchReportTickets, []string{report, list}, true},
		{"ticket detail granted", RiskDispatchReportTickets, []string{report, list, ticket}, false},
		{"risk only cannot open a ticket page", RiskDispatchReportTickets, []string{report, list, risk}, true},
		{"ticket object grant cannot cover the page", RiskDispatchReportTickets, []string{report, list, "/api/v1/tickets/0", risk}, true},
		{"risk detail missing", RiskDispatchReportRisks, []string{report, list}, true},
		{"risk detail granted", RiskDispatchReportRisks, []string{report, list, risk}, false},
		{"ticket only cannot open a risk page", RiskDispatchReportRisks, []string{report, list, ticket}, true},
		{"risk object grant cannot cover the page", RiskDispatchReportRisks, []string{report, list, ticket, "/api/v1/risk-items/0"}, true},
		{"ticket page still requires report and list", RiskDispatchReportTickets, []string{report, ticket}, true},
		{"risk page still requires report and list", RiskDispatchReportRisks, []string{list, risk}, true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var policies [][]string
			for _, path := range test.granted {
				policies = append(policies, []string{"role::" + reader, path, "GET"})
			}
			err := checkRiskDispatchReportGrants(string(model), []string{reader}, policies, test.read)
			if test.denied {
				require.ErrorIs(t, err, errcode.ErrNoPermission)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
