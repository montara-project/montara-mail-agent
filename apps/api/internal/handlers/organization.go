package handlers

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
	"montara-mail-agent/api/internal/repositories"
)

type organizationHandler struct {
	app *app.Application
}

func (h *organizationHandler) repo() *repositories.OrganizationRepository {
	return &h.app.Repositories.Organization
}

// List returns the signed-in user's organizations; a super user sees all,
// unless member=1 limits the list to their own memberships. A plain user who
// belongs to none yet gets a workspace of their own on the spot.
func (h *organizationHandler) List(c fiber.Ctx) error {
	var q dtos.OrganizationListQuery
	if err := lib.ValidateRequestQuery(c, &q); err != nil {
		return err
	}
	q.Clamp()

	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	super, err := isSuperUser(c.Context(), h.app, uid)
	if err != nil {
		return err
	}
	memberOnly := q.Member == "1" || q.Member == "true"
	memberID := uid
	if super && !memberOnly {
		memberID = uuid.Nil
	}

	params := listParams(q.ListQuery)

	organizations, err := h.repo().List(c.Context(), params, memberID)
	if err != nil {
		return err
	}
	total, err := h.repo().Count(c.Context(), params, memberID)
	if err != nil {
		return err
	}

	// A user who belongs to no organization yet gets one on the spot, so the
	// app always lands them in a workspace of their own.
	if !super && q.Search == "" && total == 0 {
		if err := h.repo().EnsurePersonalOrganization(c.Context(), uid); err != nil {
			return err
		}
		if organizations, err = h.repo().List(c.Context(), params, memberID); err != nil {
			return err
		}
		total, err = h.repo().Count(c.Context(), params, memberID)
		if err != nil {
			return err
		}
	}

	return dtos.List(c, organizations, dtos.ListMeta(int(total), q.Offset, q.Limit))
}

func (h *organizationHandler) Get(c fiber.Ctx) error {
	id, err := pathID(c, "organization")
	if err != nil {
		return err
	}
	if _, err := member(c, h.app, id); err != nil {
		return err
	}

	organization, err := h.repo().Get(c.Context(), id)
	if err != nil {
		return err
	}
	return dtos.Get(c, organization)
}

// Create makes a new organization owned by the signed-in user.
func (h *organizationHandler) Create(c fiber.Ctx) error {
	var body dtos.OrganizationBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}

	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}

	if err := h.checkOrganizationCap(c, uid); err != nil {
		return err
	}

	organization := models.Organization{Name: body.Name}
	if organization.ID, err = uuid.NewV7(); err != nil {
		return err
	}

	if err := h.repo().Insert(c.Context(), organization, uid); err != nil {
		return err
	}

	// Re-read so the response carries the DB-set timestamps.
	organization, err = h.repo().Get(c.Context(), organization.ID)
	if err != nil {
		return err
	}
	recordActivity(c, h.app, organization.ID, constant.ActivityOrganizationCreated,
		fmt.Sprintf("Created the organization %q", organization.Name), nil)
	return dtos.Created(c, organization, "organization created")
}

func (h *organizationHandler) Update(c fiber.Ctx) error {
	id, err := pathID(c, "organization")
	if err != nil {
		return err
	}
	if err := owner(c, h.app, id); err != nil {
		return err
	}

	var body dtos.OrganizationBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}

	organization := models.Organization{Name: body.Name}
	organization.ID = id

	if err := h.repo().Update(c.Context(), organization); err != nil {
		return err
	}

	organization, err = h.repo().Get(c.Context(), id)
	if err != nil {
		return err
	}
	recordActivity(c, h.app, id, constant.ActivityOrganizationUpdated,
		fmt.Sprintf("Renamed the organization to %q", organization.Name), nil)
	return dtos.OK(c, organization)
}

// SetPrune sets how long the organization's mailboxes keep synced mail.
func (h *organizationHandler) SetPrune(c fiber.Ctx) error {
	id, err := pathID(c, "organization")
	if err != nil {
		return err
	}
	if err := owner(c, h.app, id); err != nil {
		return err
	}
	var body dtos.OrganizationPruneBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	if !body.PruneDays.Set {
		return errNoPruneDays
	}
	days := body.PruneDays.Days

	if err := h.repo().SetPruneDays(c.Context(), id, days); err != nil {
		return err
	}
	organization, err := h.repo().Get(c.Context(), id)
	if err != nil {
		return err
	}
	description := "Turned off the mail clean-up"
	if days != nil {
		description = fmt.Sprintf("Set the mail clean-up to %d days", *days)
	}
	recordActivity(c, h.app, id, constant.ActivityMailPruneUpdated, description,
		map[string]any{"prune_days": days})
	return dtos.OK(c, organization)
}

// mutateLogged runs an owner-guarded by-id write, records it in the activity
// log naming the organization when readable, then answers with {message}.
func (h *organizationHandler) mutateLogged(c fiber.Ctx, action, verb string, fn func(context.Context, uuid.UUID) error, message string, trashed bool) error {
	id, err := pathID(c, "organization")
	if err != nil {
		return err
	}
	check := owner
	if trashed {
		check = ownerOfAny
	}
	if err := check(c, h.app, id); err != nil {
		return err
	}
	name := ""
	if org, err := h.repo().Get(c.Context(), id); err == nil {
		name = org.Name
	}
	if err := fn(c.Context(), id); err != nil {
		return err
	}
	recordActivity(c, h.app, id, action, orgSentence(verb, name), nil)
	return dtos.Message(c, fiber.StatusOK, message)
}

// orgSentence names the organization an entry is about, when known.
func orgSentence(verb, name string) string {
	if name == "" {
		return verb + " the organization"
	}
	return fmt.Sprintf("%s the organization %q", verb, name)
}

func (h *organizationHandler) Delete(c fiber.Ctx) error {
	return h.mutateLogged(c, constant.ActivityOrganizationDeleted, "Deleted", h.repo().Delete, "organization deleted", false)
}

func (h *organizationHandler) Restore(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	// Membership first: a non-member learns nothing, not even the plan cap.
	id, err := pathID(c, "organization")
	if err != nil {
		return err
	}
	if _, err := memberOfAny(c, h.app, id); err != nil {
		return err
	}
	if err := h.checkOrganizationCap(c, uid); err != nil {
		return err
	}
	return h.mutateLogged(c, constant.ActivityOrganizationRestored, "Restored", h.repo().Restore, "organization restored", true)
}

func (h *organizationHandler) DeletePermanently(c fiber.Ctx) error {
	return h.mutateLogged(c, constant.ActivityOrganizationPurged, "Permanently deleted", h.repo().ForceDelete, "organization permanently deleted", true)
}

// Stats returns the dashboard totals: unread inbox mail, spam and connected accounts.
func (h *organizationHandler) Stats(c fiber.Ctx) error {
	id, err := pathID(c, "organization")
	if err != nil {
		return err
	}
	if _, err := member(c, h.app, id); err != nil {
		return err
	}

	stats, err := h.app.Repositories.EmailAccount.Stats(c.Context(), id)
	if err != nil {
		return err
	}
	return dtos.Get(c, stats)
}

// checkOrganizationCap refuses a new organization when the user already owns
// the plan's cap (plans.max_organizations): free carries 2 — the personal
// workspace counts — and pro carries 10; enterprise and unknown tiers are
// unlimited (fail open, like limit <= 0).
func (h *organizationHandler) checkOrganizationCap(c fiber.Ctx, uid uuid.UUID) error {
	super, err := isSuperUser(c.Context(), h.app, uid)
	if err != nil {
		return err
	}
	if super {
		return nil
	}
	plan, err := h.app.Repositories.User.Plan(c.Context(), uid)
	if err != nil {
		return err
	}
	p, ok := h.app.PlanForTier(plan)
	if !ok || p.MaxOrganizations == nil || *p.MaxOrganizations <= 0 {
		return nil
	}
	owned, err := h.repo().CountOwned(c.Context(), uid)
	if err != nil {
		return err
	}
	if owned >= *p.MaxOrganizations {
		return apperr.New(apperr.KindForbidden,
			"You already own %d organizations, your plan's limit. Upgrade to Pro for 10.", *p.MaxOrganizations)
	}
	return nil
}
