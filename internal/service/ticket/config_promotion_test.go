package ticket

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

func TestPromotionPortableConfiguration(t *testing.T) {
	for name, defaults := range map[string]string{
		"object key":     `{"description":"tickets/2026/11/asset.png"}`,
		"stored image":   `{"description":"![logo](/api/v1/files/avatars/asset.png)"}`,
		"unknown column": `{"assigned_to":"123"}`,
		"credentials":    `{"custom_data":{"password":"synthetic"}}`,
		"duplicate":      `{"description":"first","description":"second"}`,
	} {
		t.Run(name, func(t *testing.T) {
			template := model.PromotionTemplate{Code: "standard", TypeCode: "example", OrgCode: "unit",
				Name: "Template", DefaultFields: json.RawMessage(defaults)}
			require.Error(t, normalizePromotionTemplate(&template))
		})
	}
	template := model.PromotionTemplate{Code: "standard", TypeCode: "example", OrgCode: "unit",
		Name: "Template", DefaultFields: json.RawMessage(`{"description":"Instructions","custom_data":{"grade":"one"}}`)}
	require.NoError(t, normalizePromotionTemplate(&template))

	choice := model.TicketTypeFieldInput{FieldType: "select", FieldOptions: json.RawMessage(`[{"label":"One","value":"one"}]`)}
	require.NoError(t, validatePromotionFieldOptions(choice))
	choice.FieldOptions = json.RawMessage(`[{"label":"One","value":"one","external_id":"2"}]`)
	require.Error(t, validatePromotionFieldOptions(choice))
}

func TestPromotionTransitionMetadataSeparatesNodeAndEdge(t *testing.T) {
	_, err := promotionTransitionMetadata(json.RawMessage(`{"open":{"roles":["local_identity"]}}`))
	require.Error(t, err)
	_, err = promotionTransitionMetadata(json.RawMessage(`{"open>closed":{"escalation":{"notify":["local_identity"]}}}`))
	require.Error(t, err)
	validators, err := promotionTransitionMetadata(json.RawMessage(`{"open":{"timeout_minutes":5},"open>closed":{"validator":"true"}}`))
	require.NoError(t, err)
	require.Equal(t, []string{"true"}, validators)
}

func TestPromotionDictionaryExpressionReferences(t *testing.T) {
	expressions := promotionExpressions{dictionaries: make(map[string][]string)}
	require.NoError(t, expressions.add(`lookup_dict("grade", "one") == "One"`, `lookup_dict("grade", option)`))
	require.Equal(t, map[string][]string{"grade": {"one"}}, expressions.dictionaries)
	require.Error(t, expressions.add(`lookup_dict(dynamic_type, option)`))
}

func TestPromotionTargetRejectsInvalidDeploymentID(t *testing.T) {
	const valid = "541f8a9c-293c-4ffb-b8bf-fc027fa2e4c5"
	var svc Service
	for _, invalid := range []string{"", "staging", "00000000-0000-0000-0000-000000000000", " " + valid, strings.ToUpper(valid)} {
		svc.SetPromotionDeploymentID(valid)
		require.Equal(t, valid, svc.promotionDeploymentID)
		svc.SetPromotionDeploymentID(invalid)
		target, err := svc.promotionTarget(t.Context(), nil)
		require.ErrorContains(t, err, "部署标识缺失或无效")
		require.Empty(t, target)
	}
}

func TestPromotionFieldSortOrder(t *testing.T) {
	makeBundle := func(fields ...model.TicketTypeFieldInput) model.PromotionBundle {
		return model.PromotionBundle{Format: promotionFormat, Types: []model.PromotionType{{
			Code: "example", Name: "Example", Fields: fields,
			States:      json.RawMessage(`["open","assigned","closed"]`),
			Transitions: json.RawMessage(`{"open":["assigned"],"assigned":["closed"]}`),
		}}}
	}
	input := func(key string, order int) model.TicketTypeFieldInput {
		return model.TicketTypeFieldInput{FieldKey: key, FieldLabel: key, FieldType: "input", SortOrder: order}
	}

	t.Run("plan and formal snapshot round trip", func(t *testing.T) {
		bundle := makeBundle(
			input("highest", math.MaxInt32), input("zero_z", 0), input("negative_z", -1),
			input("lowest", math.MinInt32), input("zero_a", 0), input("negative_a", -1),
		)
		var svc Service
		normalized, err := svc.normalizePromotionBundle(&bundle)
		require.NoError(t, err)

		wantKeys := []string{"lowest", "negative_z", "negative_a", "zero_z", "zero_a", "highest"}
		wantOrders := []int{math.MinInt32, -1, -1, 0, 0, math.MaxInt32}
		planned := bundle.Types[0]
		fields := normalized[planned.Code]
		require.Len(t, planned.Fields, len(wantKeys))
		require.Len(t, fields, len(wantKeys))
		snapshotFields := make([]*model.TicketTypeField, len(fields))
		for i := range fields {
			require.Equal(t, wantKeys[i], planned.Fields[i].FieldKey)
			require.Equal(t, wantOrders[i], planned.Fields[i].SortOrder, planned.Fields[i].FieldKey)
			require.Equal(t, wantKeys[i], fields[i].FieldKey)
			require.Equal(t, wantOrders[i], fields[i].SortOrder, fields[i].FieldKey)
			fields[i].TypeCode = planned.Code
			fields[i].FieldID = int64(i + 1)
			snapshotFields[i] = &fields[i]
		}
		raw, err := svc.validatedDefinitionSnapshot(promotionDraft(planned), snapshotFields)
		require.NoError(t, err)
		snapshot, err := repository.DecodeBoundTicketDefinition(planned.Code, raw)
		require.NoError(t, err)
		exported := promotionTypeFrom(&snapshot.Type, snapshot.Fields)
		require.Equal(t, planned.Fields, exported.Fields)
	})

	t.Run("reject outside PostgreSQL INT", func(t *testing.T) {
		if strconv.IntSize == 32 {
			t.Skip("out-of-range values cannot be represented as Go int on this platform")
		}
		for _, order := range []int64{math.MinInt32 - 1, math.MaxInt32 + 1} {
			t.Run(strconv.FormatInt(order, 10), func(t *testing.T) {
				var svc Service
				bundle := makeBundle(input("out_of_range", int(order)))
				_, err := svc.normalizePromotionBundle(&bundle)
				require.Error(t, err)
			})
		}
	})

	t.Run("ordinary editing keeps positional defaults", func(t *testing.T) {
		fields, err := validateFieldInputs([]model.TicketTypeFieldInput{
			input("implicit_first", 0), input("explicit", -1), input("implicit_third", 0),
		})
		require.NoError(t, err)
		require.Equal(t, []int{10, -1, 30}, []int{fields[0].SortOrder, fields[1].SortOrder, fields[2].SortOrder})
	})
}
