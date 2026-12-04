package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
)

func TestConfirmationBindsDisplayedPlan(t *testing.T) {
	plan := model.PromotionPlan{Target: "target", BundleSHA256: "bundle",
		Changes: []model.PromotionChange{{
			PromotionEntity: model.PromotionEntity{Kind: "type", Code: "example"},
			Action:          "update",
			Differences: []model.PromotionDifference{{
				Field: "name", Before: json.RawMessage(`"Before"`), After: json.RawMessage(`"After"`),
			}},
		}},
	}
	var err error
	plan.PlanSHA256, err = plan.ConfirmationDigest()
	require.NoError(t, err)

	planFile := filepath.Join(t.TempDir(), "plan.json")
	save := func() {
		t.Helper()
		raw, err := json.MarshalIndent(plan, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(planFile, raw, 0o600))
	}
	save()
	_, err = confirmation([]byte(`{}`), planFile, "")
	require.NoError(t, err)

	plan.Changes[0].Differences[0].After = json.RawMessage(`"Different"`)
	save()
	_, err = confirmation([]byte(`{}`), planFile, "")
	require.ErrorContains(t, err, "plan contents differ")
}
