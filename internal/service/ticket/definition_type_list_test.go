package ticket

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

type definitionListStore struct {
	t       *testing.T
	config  bool
	menuErr error
	reads   []string
}

func (r *definitionListStore) HasDefinitionConfigMenu(_ context.Context, actor int64, publishing bool) (bool, error) {
	require.EqualValues(r.t, 42, actor)
	require.False(r.t, publishing)
	return r.config, r.menuErr
}

func (r *definitionListStore) ListDefinitionDraftTypes(_ context.Context, _ pgx.Tx, includeInactive bool) ([]*model.TicketType, error) {
	r.reads = append(r.reads, "draft")
	types := []*model.TicketType{{Code: "active", IsActive: true}}
	if includeInactive {
		types = append(types, &model.TicketType{Code: "inactive"})
	}
	return types, nil
}

func (r *definitionListStore) ListPublishedDefinitionTypes(context.Context, pgx.Tx) ([]*model.TicketType, error) {
	r.reads = append(r.reads, "published")
	return []*model.TicketType{{Code: "published", IsActive: true}}, nil
}

func TestTicketConfigurationTypesAccess(t *testing.T) {
	menuErr := errors.New("menu lookup failed")
	for _, tc := range []struct {
		name                    string
		config, includeInactive bool
		menuErr, wantErr        error
		read                    string
		codes                   []string
	}{
		{name: "config_active", config: true, read: "draft", codes: []string{"active"}},
		{name: "config_all", config: true, includeInactive: true, read: "draft", codes: []string{"active", "inactive"}},
		{name: "reader_active", read: "published", codes: []string{"published"}},
		{name: "reader_all", includeInactive: true, wantErr: errcode.ErrNoPermission},
		{name: "menu_failure", includeInactive: true, menuErr: menuErr, wantErr: menuErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &definitionListStore{t: t, config: tc.config, menuErr: tc.menuErr}
			rows, err := listTicketConfigurationTypes(t.Context(), nil, store, 42, tc.includeInactive)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Empty(t, store.reads)
				require.Nil(t, rows)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{tc.read}, store.reads)
			var codes []string
			for _, row := range rows {
				codes = append(codes, row.Code)
			}
			require.Equal(t, tc.codes, codes)
		})
	}
}
