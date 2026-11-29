//go:build integration

package ticket

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

func TestPhase6TypeFreezeDirectPublication(t *testing.T) {
	svc, actor, org := setupTicketAdmin(t)
	ctx := context.Background()
	code := "p617_freeze_" + uniqueSuffix()
	_, err := svc.CreateTicketType(ctx, &model.CreateTicketTypeRequest{
		Code: code, Name: "Synthetic type",
		States:      rawJSON(`["open","assigned","closed","rejected","review_leaf"]`),
		Transitions: rawJSON(`{"open":["assigned","closed","rejected","review_leaf"],"closed":["open"]}`),
	})
	require.NoError(t, err)
	published := publishD01(t, svc, code, actor)

	create := func() *model.Ticket {
		t.Helper()
		tk, err := svc.Create(ctx, &model.CreateTicketRequest{TypeCode: code, Title: "Synthetic ticket", OrgID: org()}, actor)
		require.NoError(t, err)
		return tk
	}
	move := func(tk *model.Ticket, status string) {
		t.Helper()
		after, err := svc.Transition(ctx, &model.TransitionTicketRequest{ID: tk.ID, To: status}, actor)
		require.NoError(t, err)
		require.Equal(t, status, after.Status)
		require.Equal(t, tk.DefinitionVersion, after.DefinitionVersion)
	}
	for _, terminal := range []string{StatusClosed, StatusRejected} {
		move(create(), terminal)
	}
	leaf := create()
	move(leaf, "review_leaf")
	open := create()

	description := "Edited description"
	_, err = svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{Description: &description})
	require.NoError(t, err)
	metadata := publishD01(t, svc, code, actor)
	require.Equal(t, published.DefinitionVersion+1, metadata.DefinitionVersion)
	draft, err := svc.ticketRepo.GetTicketType(ctx, code)
	require.NoError(t, err)
	same, changed, err := svc.PublishTicketType(ctx, draft, actor)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, metadata.DefinitionHash, same.DefinitionHash)

	assertFrozen := func(t *testing.T) {
		t.Helper()
		before, err := svc.ticketRepo.GetTicketType(ctx, code)
		require.NoError(t, err)
		beforeFields, err := svc.ListTicketTypeFieldsAdmin(ctx, code)
		require.NoError(t, err)
		result, changed, err := svc.PublishTicketType(ctx, before, actor)
		requireErrCode(t, err, errcode.ErrConflict.Code)
		require.False(t, changed)
		require.Nil(t, result)
		after, err := svc.ticketRepo.GetTicketType(ctx, code)
		require.NoError(t, err)
		require.Equal(t, before, after)
		afterFields, err := svc.ListTicketTypeFieldsAdmin(ctx, code)
		require.NoError(t, err)
		require.Equal(t, beforeFields, afterFields)
		stored, err := svc.ticketRepo.GetTicketDefinitionTx(ctx, testPool, code, metadata.DefinitionVersion)
		require.NoError(t, err)
		require.Equal(t, metadata.DefinitionHash, stored.DefinitionHash)
		require.JSONEq(t, string(metadata.Snapshot), string(stored.Snapshot))
		var count int
		require.NoError(t, testPool.QueryRow(ctx, `SELECT count(*) FROM ticket_type_definitions WHERE type_code=$1`, code).Scan(&count))
		require.Equal(t, int(metadata.DefinitionVersion), count)
	}

	_, err = svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{TransitionMeta: rawJSON(`{"open":{"sla_due_hours":4}}`)})
	require.NoError(t, err, "draft workflow save remains available")
	t.Run("workflow", assertFrozen)
	_, err = svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{TransitionMeta: rawJSON(`{}`)})
	require.NoError(t, err)
	_, err = svc.ReplaceTicketTypeFields(ctx, code, &model.ReplaceTypeFieldsRequest{Fields: []model.TicketTypeFieldInput{
		{FieldKey: "environment", FieldLabel: "Environment", FieldType: "input"},
	}})
	require.NoError(t, err, "draft field save remains available")
	move(open, StatusClosed)
	// A graph leaf is still in flight under the ticket status contract.
	t.Run("fields_with_only_custom_leaf_in_flight", assertFrozen)

	// The in-flight leaf is deleted by an authorized actor. The two terminal
	// tickets and the closed former open ticket are still present.
	require.NoError(t, svc.Delete(ctx, leaf.ID, actor))
	_, err = svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{TransitionMeta: rawJSON(`{"open":{"sla_due_hours":4}}`)})
	require.NoError(t, err)
	final := publishD01(t, svc, code, actor)
	require.Equal(t, metadata.DefinitionVersion+1, final.DefinitionVersion)
	require.Contains(t, string(final.Snapshot), "environment")
	require.Contains(t, string(final.Snapshot), "sla_due_hours")
}

func TestPhase6TypeStopPreservesPinnedHandling(t *testing.T) {
	svc, actor, org := setupTicketAdmin(t)
	ctx := context.Background()
	code := "p617_stop_" + uniqueSuffix()
	_, err := svc.CreateTicketType(ctx, &model.CreateTicketTypeRequest{Code: code, Name: "Synthetic type"})
	require.NoError(t, err)
	_, err = svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{TransitionMeta: rawJSON(`{"assigned":{"sla_due_hours":2}}`)})
	require.NoError(t, err)
	first := publishD01(t, svc, code, actor)
	req := &model.CreateTicketRequest{TypeCode: code, Title: "Synthetic ticket", OrgID: org()}
	old, err := svc.Create(ctx, req, actor)
	require.NoError(t, err)

	require.NoError(t, svc.Close(ctx, &model.CloseTicketRequest{ID: old.ID}, actor))
	_, err = svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{TransitionMeta: rawJSON(`{"assigned":{"sla_due_hours":5}}`)})
	require.NoError(t, err)
	current := publishD01(t, svc, code, actor)
	req.DefinitionVersion, req.DefinitionHash = strconv.FormatInt(first.DefinitionVersion, 10), first.DefinitionHash
	_, err = svc.Create(ctx, req, actor)
	require.ErrorIs(t, err, errcode.ErrConcurrentModification)

	req.DefinitionVersion, req.DefinitionHash = strconv.FormatInt(current.DefinitionVersion, 10), current.DefinitionHash
	prepared, err := svc.PrepareRiskDispatchCreate(ctx, req, actor)
	require.NoError(t, err)
	inactive, err := svc.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{IsActive: boolPtr(false)})
	require.NoError(t, err)
	require.False(t, inactive.IsActive)

	_, err = svc.Create(ctx, req, actor)
	require.ErrorIs(t, err, errcode.ErrTicketTypeNotFound)
	_, err = svc.Create(ctx, &model.CreateTicketRequest{TypeCode: code, Title: "No preview", OrgID: org()}, actor)
	require.ErrorIs(t, err, errcode.ErrTicketTypeNotFound)
	require.ErrorIs(t, repository.WithIAMCommandGuard(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := svc.LockRiskDispatchCreateTx(ctx, tx, prepared)
		return err
	}), errcode.ErrTicketTypeNotFound)
	_, _, err = svc.PublishTicketType(ctx, inactive, actor)
	require.ErrorIs(t, err, errcode.ErrTicketTypeNotFound)

	_, err = svc.Transition(ctx, &model.TransitionTicketRequest{ID: old.ID, To: StatusOpen}, actor)
	require.NoError(t, err)
	_, err = svc.Transition(ctx, &model.TransitionTicketRequest{ID: old.ID, To: StatusAssigned}, actor)
	require.NoError(t, err)
	read, err := svc.Get(ctx, old.ID, actor)
	require.NoError(t, err)
	require.Equal(t, StatusAssigned, read.Status)
	require.NotNil(t, read.SLADueAt)
	require.Equal(t, 2*time.Hour, read.SLADueAt.Sub(*read.StatusChangedAt))
	assertD01InstanceWire(t, read, "exact", first)
	var count int
	require.NoError(t, testPool.QueryRow(ctx, `SELECT count(*) FROM tickets WHERE type_code=$1`, code).Scan(&count))
	require.Equal(t, 1, count)
}
