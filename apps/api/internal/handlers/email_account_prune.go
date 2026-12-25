package handlers

import (
	"cmp"
	"fmt"

	"github.com/gofiber/fiber/v3"

	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
)

var errNoPruneDays = apperr.New(apperr.KindBadRequest, "prune_days is required; it may be null")

// ownedAccount is account for the owner of its organization only: pruned mail
// does not come back with the next sync.
func (h *emailAccountHandler) ownedAccount(c fiber.Ctx) (models.EmailAccount, error) {
	account, err := h.account(c)
	if err != nil {
		return account, err
	}
	return account, owner(c, h.app, account.OrganizationID)
}

// SetPrune sets how long one mailbox keeps synced mail.
func (h *emailAccountHandler) SetPrune(c fiber.Ctx) error {
	account, err := h.ownedAccount(c)
	if err != nil {
		return err
	}
	var body dtos.EmailAccountPruneBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	if !body.PruneDays.Set {
		return errNoPruneDays
	}
	days := body.PruneDays.Days

	if err := h.repo().SetPruneDays(c.Context(), account.ID, days); err != nil {
		return err
	}
	account.PruneDays = days

	setting := "the organization's setting"
	if days != nil {
		setting = "never"
		if *days > 0 {
			setting = fmt.Sprintf("%d days", *days)
		}
	}
	recordActivity(c, h.app, account.OrganizationID, constant.ActivityMailPruneUpdated,
		fmt.Sprintf("Set the mail clean-up of %s to %s", account.Email, setting),
		map[string]any{"email": account.Email, "prune_days": days})
	return dtos.OK(c, account)
}

// Prune runs the daily prune on one mailbox now, with its saved days.
func (h *emailAccountHandler) Prune(c fiber.Ctx) error {
	account, err := h.ownedAccount(c)
	if err != nil {
		return err
	}
	organization, err := h.app.Repositories.Organization.Get(c.Context(), account.OrganizationID)
	if err != nil {
		return err
	}
	var off int
	days := cmp.Or(account.PruneDays, organization.PruneDays, &off)
	if *days == 0 {
		return apperr.New(apperr.KindBadRequest, "the mail clean-up is off for this mailbox")
	}

	deleted, err := h.app.Repositories.Mail.Prune(c.Context(), account.ID)
	if err != nil {
		return err
	}
	if deleted > 0 {
		recordActivity(c, h.app, account.OrganizationID, constant.ActivityMailPruned,
			fmt.Sprintf("Cleaned up %d mails older than %d days from %s", deleted, *days, account.Email),
			map[string]any{"email": account.Email, "prune_days": *days, "deleted": deleted})
	}
	return dtos.OK(c, fiber.Map{"deleted": deleted})
}
