package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/models"
)

type billingHandler struct{ app *app.Application }

// abandonedCheckoutAge is when a new checkout replaces a pending one: an hour
// past the QRIS's own expiry, so a payment in flight still lands.
const abandonedCheckoutAge = 2 * time.Hour

// borderPayCheckout calls BorderPay's create-payment API: a QRIS payment for
// amount rupiah under referenceID, returning the user to returnURL. Shared by
// the token top-ups (quota.go) and the billing module's checkouts.
func borderPayCheckout(ctx context.Context, a *app.Application, amount int64, referenceID, returnURL string) (string, error) {
	cfg := a.Config.BorderPay
	body, err := json.Marshal(map[string]any{
		"amount":       amount,
		"method":       "qris",
		"reference_id": referenceID,
		"return_url":   returnURL,
	})
	if err != nil {
		return "", err
	}
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/api/v1/payments", bytes.NewReader(body))
	if reqErr != nil {
		return "", reqErr
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, respErr := a.HTTPClient.Do(req)
	if respErr != nil {
		return "", apperr.New(apperr.KindBadGateway, "couldn't reach BorderPay: try again")
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated {
		a.Logger.Warn("borderpay create payment failed", "status", resp.StatusCode, "body", string(raw))
		return "", apperr.New(apperr.KindBadGateway, "BorderPay refused the payment: try again")
	}
	var out struct {
		PayURL string `json:"pay_url"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.PayURL == "" {
		return "", apperr.New(apperr.KindBadGateway, "BorderPay answered something unexpected")
	}
	return out.PayURL, nil
}

// Plans lists the active plans for the pricing UI.
func (h *billingHandler) Plans(c fiber.Ctx) error {
	plans, err := h.app.Repositories.Plan.List(c.Context())
	if err != nil {
		return err
	}
	return dtos.List(c, plans, dtos.ListMeta(len(plans), 0, len(plans)))
}

// UpdatePlan edits a plan's pricing and enforcement limits (super user only,
// Cloud Edition only). Reloads the in-memory plan catalog so new weekly_tokens
// and limits take effect immediately without a restart.
func (h *billingHandler) UpdatePlan(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	super, err := isSuperUser(c.Context(), h.app, uid)
	if err != nil {
		return err
	}
	if !super {
		return apperr.New(apperr.KindForbidden, "only a super user can update plans")
	}

	code := strings.TrimSpace(c.Params("code"))
	if code == "" {
		return apperr.New(apperr.KindBadRequest, "plan code is required")
	}
	var body dtos.BillingPlanUpdateBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	if body.Amount < 0 {
		return apperr.New(apperr.KindBadRequest, "amount must be 0 or greater")
	}
	if body.DiscountAmount < 0 || body.DiscountAmount > body.Amount {
		return apperr.New(apperr.KindBadRequest, "discount_amount must be between 0 and amount")
	}
	if body.MaxEmailAccounts != nil && *body.MaxEmailAccounts <= 0 {
		return apperr.New(apperr.KindBadRequest, "max_email_accounts must be positive or unlimited")
	}
	if body.MaxOrganizations != nil && *body.MaxOrganizations <= 0 {
		return apperr.New(apperr.KindBadRequest, "max_organizations must be positive or unlimited")
	}
	if body.WeeklyTokens != nil && *body.WeeklyTokens <= 0 {
		return apperr.New(apperr.KindBadRequest, "weekly_tokens must be positive or unlimited")
	}

	updated, err := h.app.Repositories.Plan.Update(c.Context(), code, models.Plan{
		Name:             strings.TrimSpace(body.Name),
		Description:      strings.TrimSpace(body.Description),
		Amount:           body.Amount,
		DiscountAmount:   body.DiscountAmount,
		DiscountEndsAt:   body.DiscountEndsAt,
		MaxEmailAccounts: body.MaxEmailAccounts,
		MaxOrganizations: body.MaxOrganizations,
		WeeklyTokens:     body.WeeklyTokens,
	})
	if err != nil {
		return err
	}
	if err := h.app.ReloadPlans(c.Context()); err != nil {
		return err
	}
	return dtos.OK(c, updated)
}

// Subscription returns the signed-in user's live (pending or active)
// subscription, or null when they have none.
func (h *billingHandler) Subscription(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	sub, err := h.app.Repositories.Subscription.LiveByUser(c.Context(), uid)
	if apperr.IsNotFound(err) {
		return dtos.OK(c, nil)
	}
	if err != nil {
		return err
	}
	return dtos.OK(c, sub)
}

// Checkout starts a subscription: a pending subscription row plus a
// BorderPay QRIS checkout; the webhook activates it on payment.
func (h *billingHandler) Checkout(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	if h.app.Config.BorderPay.APIKey == "" {
		return apperr.New(apperr.KindUnavailable, "Billing is not available on this server")
	}
	var body dtos.BillingCheckoutBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	plan, err := h.app.Repositories.Plan.ByCode(c.Context(), body.PlanCode)
	if err != nil {
		return err
	}
	if !plan.Active || plan.BillingInterval == nil {
		return apperr.New(apperr.KindBadRequest, "This plan cannot be purchased")
	}
	// BorderPay's QRIS lasts an hour, so an older checkout can't be paid anymore.
	if err := h.app.Repositories.Subscription.ExpirePending(c.Context(), uid, abandonedCheckoutAge); err != nil {
		return err
	}
	_, liveErr := h.app.Repositories.Subscription.LiveByUser(c.Context(), uid)
	if liveErr == nil {
		return apperr.New(apperr.KindConflict, "You already have a subscription in progress")
	} else if !apperr.IsNotFound(liveErr) {
		return liveErr
	}

	amount := plan.EffectivePrice(time.Now())
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	sub := models.Subscription{
		ID: id, UserID: uid, PlanID: plan.ID,
		Amount: amount, Currency: plan.Currency, ReferenceID: id.String(),
		PlanCode: plan.Code, PlanName: plan.Name, BillingInterval: plan.BillingInterval,
	}
	if err := h.app.Repositories.Subscription.Create(c.Context(), sub); err != nil {
		return err
	}
	returnURL := strings.TrimSuffix(h.app.Config.BorderPay.ReturnURL, "/")
	payURL, err := borderPayCheckout(c.Context(), h.app, amount, sub.ReferenceID, returnURL)
	if err != nil {
		// Nothing to pay at: free the user's one live subscription for a
		// retry, even when the request itself was cancelled.
		expireCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Context()), 5*time.Second)
		defer cancel()
		if expireErr := h.app.Repositories.Subscription.ExpireCheckout(expireCtx, id); expireErr != nil {
			h.app.Logger.Warn("expire failed checkout", "subscription", id, "error", expireErr)
		}
		return err
	}
	sub.PayURL = payURL
	if err := h.app.Repositories.Subscription.SetPayment(c.Context(), id, payURL); err != nil {
		return err
	}
	return dtos.Created(c, sub, "subscription checkout created")
}

// Wallet returns the signed-in user's IDR balance.
func (h *billingHandler) Wallet(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	balance, err := h.app.Repositories.Wallet.Balance(c.Context(), uid)
	if err != nil {
		return err
	}
	return dtos.OK(c, models.WalletBalance{BalanceIDR: balance})
}

// WalletTopup starts an IDR top-up for the wallet: min Rp10.000, any amount,
// through BorderPay's QRIS checkout; the webhook credits the wallet.
func (h *billingHandler) WalletTopup(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	if h.app.Config.BorderPay.APIKey == "" {
		return apperr.New(apperr.KindUnavailable, "Top up is not available on this server")
	}
	var body dtos.BillingWalletTopupBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	if body.AmountIDR < 10_000 {
		return apperr.New(apperr.KindBadRequest, "The smallest top-up is Rp10.000")
	}
	// wallet_topups.amount_idr is an INTEGER.
	if body.AmountIDR > math.MaxInt32 {
		return apperr.New(apperr.KindBadRequest, "This top-up is too large")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	t := models.WalletTopup{ID: id, UserID: uid, AmountIDR: body.AmountIDR, ReferenceID: id.String()}
	if err := h.app.Repositories.Wallet.CreateTopup(c.Context(), t); err != nil {
		return err
	}
	returnURL := strings.TrimSuffix(h.app.Config.BorderPay.ReturnURL, "/")
	payURL, err := borderPayCheckout(c.Context(), h.app, body.AmountIDR, t.ReferenceID, returnURL)
	if err != nil {
		return err
	}
	if err := h.app.Repositories.Wallet.SetTopupPayment(c.Context(), id, payURL); err != nil {
		return err
	}
	t.PayURL = payURL
	return dtos.Created(c, t, "wallet top-up created")
}

// WalletTopups returns one page of the wallet top-up history.
func (h *billingHandler) WalletTopups(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	var q dtos.ListQuery
	if err := lib.ValidateRequestQuery(c, &q); err != nil {
		return err
	}
	q.Clamp()
	topups, err := h.app.Repositories.Wallet.ListTopupsByUser(c.Context(), uid, q.Offset, q.Limit)
	if err != nil {
		return err
	}
	total, err := h.app.Repositories.Wallet.CountTopupsByUser(c.Context(), uid)
	if err != nil {
		return err
	}
	return dtos.List(c, topups, dtos.ListMeta(total, q.Offset, q.Limit))
}

// WalletTopupByID returns one of the signed-in user's wallet top-ups, for the
// invoice page.
func (h *billingHandler) WalletTopupByID(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.New(apperr.KindNotFound, "record not found in wallet_topups")
	}
	t, err := h.app.Repositories.Wallet.TopupByIDForUser(c.Context(), id, uid)
	if err != nil {
		return err
	}
	return dtos.OK(c, t)
}

// AutoRenew flips the subscription's renewal switch; the daily sweep honors
// it at period end. The user can switch it back on until the sweep expires
// the row.
func (h *billingHandler) AutoRenew(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	var body dtos.BillingAutoRenewBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	if err := h.app.Repositories.Subscription.SetAutoRenew(c.Context(), uid, body.Enabled); err != nil {
		return err
	}
	return dtos.Message(c, fiber.StatusOK, "auto-renew updated")
}
