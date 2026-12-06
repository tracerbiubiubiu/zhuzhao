package ticket

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

type deadlineQueryProbe struct {
	pgx.Tx
	sql  string
	args []any
	err  error
}

func (p *deadlineQueryProbe) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.sql = strings.Join(strings.Fields(sql), " ")
	p.args = args
	return nil, p.err
}

func TestDeadlineCandidateQuery(t *testing.T) {
	probe := &deadlineQueryProbe{err: errors.New("query failed")}
	_, err := deadlineCandidates(t.Context(), probe, repository.BoundTicketReminderRules{TypeCode: "incident", DefinitionVersion: 7}, StatusAssigned)
	require.ErrorIs(t, err, probe.err)
	require.Equal(t, []any{"incident", StatusAssigned, int64(7)}, probe.args)
	require.Contains(t, probe.sql, "assigned_to IS NOT NULL OR escalation_supervisor_id IS NOT NULL")
	require.Contains(t, probe.sql, "NOT EXISTS (SELECT 1 FROM ticket_reminders r WHERE r.ticket_id = tickets.id AND r.state = 'deadline:' || $2)")
	require.True(t, strings.HasSuffix(probe.sql, "ORDER BY sla_due_at ASC, id ASC LIMIT 500"))
}
