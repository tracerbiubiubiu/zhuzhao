package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type notificationCleanupProbe struct {
	pgx.Tx
	calls   int
	failure error
}

func (p *notificationCleanupProbe) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	p.calls++
	if p.calls == 1 {
		return pgconn.NewCommandTag("DELETE 1000"), nil
	}
	return pgconn.CommandTag{}, p.failure
}

func TestNotificationCleanupReportsCommittedBatchesOnError(t *testing.T) {
	probe := &notificationCleanupProbe{failure: errors.New("second batch failed")}
	n, err := cleanupExpiredNotifications(t.Context(), probe, 30)
	require.ErrorIs(t, err, probe.failure)
	require.EqualValues(t, 1000, n)
	require.Equal(t, 2, probe.calls)
}
