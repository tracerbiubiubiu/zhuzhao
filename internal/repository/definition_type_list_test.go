package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

type draftListQueryTx struct {
	pgx.Tx
	sql  string
	args []any
	err  error
}

func (tx *draftListQueryTx) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	tx.sql, tx.args = sql, args
	return nil, tx.err
}

func TestTicketConfigurationTypesDraftQuery(t *testing.T) {
	for _, tc := range []struct {
		name            string
		includeInactive bool
	}{{"active", false}, {"all", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &draftListQueryTx{err: errors.New("query probe")}
			_, err := (&TicketRepo{}).ListDefinitionDraftTypes(t.Context(), tx, tc.includeInactive)
			require.ErrorIs(t, err, tx.err)
			require.True(t, strings.HasSuffix(strings.Join(strings.Fields(tx.sql), " "), "FROM ticket_types WHERE is_active OR $1::boolean ORDER BY id"))
			require.Equal(t, []any{tc.includeInactive}, tx.args)
		})
	}
}
