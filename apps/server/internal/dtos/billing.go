package dtos

import (
	"time"

	"montara-mail-agent/server/internal/lib/validator"
)

// BillingCheckoutBody is the subscription checkout payload.
type BillingCheckoutBody struct {
	PlanCode string `json:"plan_code"`
}

func (dto BillingCheckoutBody) Validate(v *validator.MapValidator) {
	v.Field("plan_code").Required().String().MaxLen(64)
}

// BillingPlanUpdateBody is the super-user payload for editing a plan's pricing
// and enforcement limits. Nil limits mean unlimited.
type BillingPlanUpdateBody struct {
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	Amount           int64      `json:"amount"`
	DiscountAmount   int64      `json:"discount_amount"`
	DiscountEndsAt   *time.Time `json:"discount_ends_at"`
	MaxEmailAccounts *int       `json:"max_email_accounts"`
	MaxOrganizations *int       `json:"max_organizations"`
	WeeklyTokens     *int64     `json:"weekly_tokens"`
}

func (dto BillingPlanUpdateBody) Validate(v *validator.MapValidator) {
	v.Field("name").Required().String().MaxLen(80)
	v.Field("description").String().MaxLen(300)
}

// BillingAutoRenewBody is the auto-renew toggle payload.
type BillingAutoRenewBody struct {
	Enabled bool `json:"enabled"`
}

func (dto BillingAutoRenewBody) Validate(v *validator.MapValidator) {
	// A bool needs nothing beyond its presence in the JSON body.
	v.Field("enabled")
}

// BillingWalletTopupBody is the wallet top-up payload; the amount is rupiah.
type BillingWalletTopupBody struct {
	AmountIDR int64 `json:"amount_idr"`
}

func (dto BillingWalletTopupBody) Validate(v *validator.MapValidator) {
	v.Field("amount_idr").Required()
}
