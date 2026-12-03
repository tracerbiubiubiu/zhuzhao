package ticket

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
)

func TestD02AvailableActionAllowsEvidenceInputBeforeValidation(t *testing.T) {
	ticket := &model.Ticket{Status: "working", Revision: 7, CustomData: json.RawMessage(`{}`)}
	ttype := &model.TicketType{
		Transitions: json.RawMessage(`{"working":["review"]}`),
		TransitionMeta: json.RawMessage(`{"working>review":{
			"roles":["assignee"], "validator":"repair_plan != ''",
			"collect_fields":[{"key":"repair_plan","required":true}]}}`),
	}
	ref := &model.TicketDefinitionRef{TypeCode: "remediation", DefinitionVersion: 2}
	got, err := availableTicketActionContracts(context.Background(), ticket, ttype, ref, transitionActor{IsAssignee: true})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "review", got[0].To)
	require.Equal(t, int64(7), got[0].ExpectedRevision)
	require.Equal(t, "repair_plan", got[0].CollectFields[0].Key)
	require.True(t, got[0].CollectFields[0].Required)

	got, err = availableTicketActionContracts(context.Background(), ticket, ttype, ref, transitionActor{})
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestAssignmentEntriesFollowEachBoundEdge(t *testing.T) {
	yes, no := true, false
	owner := int64(12)
	ctx := context.WithValue(context.Background(), ticketCommandRolesKey{}, ticketCommandRoles{actor: 11})
	s := &Service{delegation: initialRiskDelegation{}}
	const graph = `{"open":["assigned"],"assigned":["open"]}`
	for _, tc := range []struct {
		name, status, graph, meta string
		owner                     *int64
		assign, unassign          *bool
	}{
		{"open", StatusOpen, graph, "{}", nil, &yes, &no},
		{"no return edge", StatusAssigned, `{"open":["assigned"]}`, "{}", &owner, &yes, &no},
		{"condition rejects assign", StatusOpen, graph, `{"open>assigned":{"roles":["creator"]}}`, nil, &no, &no},
		{"validator rejects clear", StatusAssigned, graph, `{"assigned>open":{"validator":"priority == 1"}}`, &owner, &yes, &no},
		{"evidence edge", StatusOpen, graph, `{"open>assigned":{"comment_required":true}}`, nil, &no, &no},
		{"B3 edge", StatusOpen, graph, `{"open>assigned":{"post_actions":[{"name":"spawn_task","params":{"action":"ticket.evidence.report.generate"}}]}}`, nil, &no, &no},
		{"unknown validator", StatusAssigned, graph, `{"assigned>open":{"validator":"("}}`, &owner, &yes, nil},
		{"unreadable condition", StatusOpen, graph, `{"open>assigned":{"roles":1}}`, nil, nil, &no},
		{"same state", StatusInProgress, graph, "{}", &owner, &yes, &yes},
		{"closed", StatusClosed, graph, "{}", &owner, &no, &no},
		{"cancelled", StatusCancelled, graph, "{}", &owner, &no, &no},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := &model.Ticket{Status: tc.status, AssignedTo: tc.owner, Priority: 3}
			typ := &model.TicketType{Transitions: json.RawMessage(tc.graph), TransitionMeta: json.RawMessage(tc.meta)}
			require.Equal(t, tc.assign, s.assignmentEntry(ctx, row, typ, 11, false))
			require.Equal(t, tc.unassign, s.assignmentEntry(ctx, row, typ, 11, true))
		})
	}
}
