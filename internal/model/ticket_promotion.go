package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

const TicketPromotionPath = "/api/v1/ticket-types/config-promotion"
const TicketPromotionMaxBundle = 2 << 20
const TicketPromotionMaxBody = TicketPromotionMaxBundle + 1024

// PromotionBundle contains only portable business configuration. The target
// resolves every reference and allocates its own database identities.
type PromotionBundle struct {
	Format    int                 `json:"format"`
	Types     []PromotionType     `json:"types"`
	Templates []PromotionTemplate `json:"templates"`
}

type PromotionType struct {
	Code            string                 `json:"code"`
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	States          json.RawMessage        `json:"states"`
	Transitions     json.RawMessage        `json:"transitions"`
	TransitionMeta  json.RawMessage        `json:"transition_meta"`
	DefaultSLAHours int                    `json:"default_sla_hours"`
	Fields          []TicketTypeFieldInput `json:"fields"`
}

type PromotionTemplate struct {
	Code              string          `json:"code"`
	TypeCode          string          `json:"type_code"`
	OrgCode           string          `json:"org_code"`
	Name              string          `json:"name"`
	DefaultPriority   int             `json:"default_priority"`
	DefaultSLAMinutes *int            `json:"default_sla_minutes"`
	DefaultFields     json.RawMessage `json:"default_fields"`
}

type PromotionEntity struct {
	Kind string `json:"kind"`
	Code string `json:"code"`
}

type PromotionDifference struct {
	Field  string          `json:"field"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

type PromotionChange struct {
	PromotionEntity
	Action      string                `json:"action"`
	Baseline    string                `json:"baseline_sha256"`
	Differences []PromotionDifference `json:"differences"`
	Current     *PromotionTypeState   `json:"current,omitempty"`
}

type PromotionReference struct {
	Kind        string   `json:"kind"`
	Code        string   `json:"code"`
	Fingerprint string   `json:"sha256"`
	Options     []string `json:"options,omitempty"`
}

type PromotionPlan struct {
	Target       string               `json:"target"`
	BundleSHA256 string               `json:"bundle_sha256"`
	PlanSHA256   string               `json:"plan_sha256"`
	Changes      []PromotionChange    `json:"changes"`
	References   []PromotionReference `json:"references"`
}

// ConfirmationDigest binds the operator-visible plan to the digest sent to Core.
func (plan PromotionPlan) ConfirmationDigest() (string, error) {
	plan.PlanSHA256 = ""
	data, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

type PromotionApplyRequest struct {
	Bundle       PromotionBundle `json:"bundle"`
	Target       string          `json:"target"`
	BundleSHA256 string          `json:"bundle_sha256"`
	PlanSHA256   string          `json:"plan_sha256"`
	ChangeRef    string          `json:"change_ref,omitempty"`
}

type PromotionResult struct {
	PromotionEntity
	BeforeSHA256 string `json:"before_sha256"`
	AfterSHA256  string `json:"after_sha256"`
	Changed      bool   `json:"changed"`
}

type PromotionReceipt struct {
	OperationID  string            `json:"operation_id"`
	Target       string            `json:"target"`
	BundleSHA256 string            `json:"bundle_sha256"`
	PlanSHA256   string            `json:"plan_sha256"`
	ChangeRef    string            `json:"change_ref,omitempty"`
	Results      []PromotionResult `json:"results"`
}

type PromotionTypeState struct {
	Code       string               `json:"code"`
	Active     bool                 `json:"active"`
	Definition *TicketDefinitionRef `json:"definition"`
}

type PromotionInspection struct {
	Bundle     PromotionBundle      `json:"bundle"`
	Types      []PromotionTypeState `json:"types"`
	References []PromotionReference `json:"references"`
}
