package handlers

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/mailsync"
	"montara-mail-agent/api/internal/models"
)

// Drafts lists one organization's draft queue.
func (h *agentHandler) Drafts(c fiber.Ctx) error {
	var q dtos.AgentDraftsQuery
	if err := lib.ValidateRequestQuery(c, &q); err != nil {
		return err
	}
	orgID, err := uuid.Parse(q.OrganizationID)
	if err != nil {
		return apperr.New(apperr.KindBadRequest, "invalid organization id")
	}
	if _, err := member(c, h.app, orgID); err != nil {
		return err
	}

	drafts, err := h.app.Repositories.Agent.Drafts(c.Context(), orgID, q.Status, 50)
	if err != nil {
		return err
	}
	return dtos.List(c, drafts, dtos.ListMeta(len(drafts), 0, len(drafts)))
}

// UpdateDraft saves what the user changed in a queued draft, for a later review.
func (h *agentHandler) UpdateDraft(c fiber.Ctx) error {
	draft, _, err := h.pendingDraft(c)
	if err != nil {
		return err
	}
	var body dtos.DraftBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	if err := editDraft(&draft, body); err != nil {
		return err
	}
	if err := h.app.Repositories.Agent.SaveDraft(c.Context(), &draft); err != nil {
		return err
	}
	return dtos.OK(c, draft)
}

// ApproveDraft sends a queued draft: as it is, or, with a body, as the user
// edited it, with the files they attached.
func (h *agentHandler) ApproveDraft(c fiber.Ctx) error {
	draft, uid, err := h.pendingDraft(c)
	if err != nil {
		return err
	}
	var attachments []mailsync.Attachment
	if len(c.Body()) > 0 {
		var body dtos.DraftBody
		if attachments, err = mailBody(c, &body); err != nil {
			return err
		}
		if err := editDraft(&draft, body); err != nil {
			return err
		}
	}
	if draft, err = h.decideDraft(c, draft, models.AgentDraftSent, uid); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(c.Context(), 2*time.Minute)
	defer cancel()
	if err := h.sendDraft(ctx, draft, attachments); err != nil {
		if reopenErr := h.app.Repositories.Agent.ReopenDraft(context.WithoutCancel(c.Context()), draft.ID); reopenErr != nil {
			h.app.Logger.Warn("could not reopen failed draft", "draft", draft.ID, "error", reopenErr)
		}
		return apperr.New(apperr.KindBadGateway, "the mail server refused the draft: %v", err)
	}
	what := "the AI agent's queued reply"
	if draft.CreatedBy != nil {
		what = "a job application"
	}
	h.app.Repositories.ActivityLog.Record(context.Background(), models.ActivityLog{
		UserID:         draft.DecidedBy,
		OrganizationID: &draft.OrganizationID,
		Action:         constant.ActivityMailSent,
		Description:    fmt.Sprintf("Sent %s, to %s", what, strings.Join(draft.To, ", ")),
		UserAgent:      "montara-agent",
	})
	return dtos.OK(c, draft)
}

// DiscardDraft drops a queued draft.
func (h *agentHandler) DiscardDraft(c fiber.Ctx) error {
	draft, uid, err := h.pendingDraft(c)
	if err != nil {
		return err
	}
	if draft, err = h.decideDraft(c, draft, models.AgentDraftDiscarded, uid); err != nil {
		return err
	}
	return dtos.OK(c, draft)
}

// pendingDraft loads the draft in the path while it still waits for a
// decision, and the caller, who must belong to its organization.
func (h *agentHandler) pendingDraft(c fiber.Ctx) (models.AgentDraft, uuid.UUID, error) {
	id, err := pathID(c, "draft")
	if err != nil {
		return models.AgentDraft{}, uuid.Nil, err
	}
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return models.AgentDraft{}, uuid.Nil, apperr.ErrUnauthorized
	}
	draft, err := h.app.Repositories.Agent.Draft(c.Context(), id)
	if err != nil {
		return draft, uid, err
	}
	if _, err := member(c, h.app, draft.OrganizationID); err != nil {
		return draft, uid, err
	}
	if draft.Status != models.AgentDraftPending {
		return draft, uid, apperr.New(apperr.KindConflict, "this draft was already %s", draft.Status)
	}
	return draft, uid, nil
}

// decideDraft saves a pending draft with its new status and who decided.
func (h *agentHandler) decideDraft(c fiber.Ctx, draft models.AgentDraft, status string, uid uuid.UUID) (models.AgentDraft, error) {
	draft.Status = status
	draft.DecidedBy = &uid
	err := h.app.Repositories.Agent.SaveDraft(c.Context(), &draft)
	return draft, err
}

// editDraft puts the user's version of the mail into the draft. A reply keeps
// its subject, which always follows from the mail it answers.
func editDraft(draft *models.AgentDraft, body dtos.DraftBody) error {
	if len(body.To)+len(body.Cc) > dtos.MaxRecipients {
		return apperr.New(apperr.KindBadRequest, "a mail goes to at most %d addresses", dtos.MaxRecipients)
	}
	draft.To, draft.Cc = body.To, body.Cc
	draft.Text, draft.HTML = body.Text, body.HTML
	if draft.MailID == nil {
		draft.Subject = body.Subject
	}
	if body.UpdatedAt != nil {
		draft.UpdatedAt = *body.UpdatedAt
	}
	return nil
}

// sendDraft sends an approved draft: a job application as a new mail, anything
// else as a reply to the mail it came from.
func (h *agentHandler) sendDraft(ctx context.Context, draft models.AgentDraft, attachments []mailsync.Attachment) error {
	if draft.MailID == nil && draft.CreatedBy == nil {
		return fmt.Errorf("the draft names no email to reply to")
	}
	account, err := h.app.Repositories.EmailAccount.Get(ctx, draft.EmailAccountID)
	if err != nil {
		return err
	}
	// Without HTML from the editor, the text stands in, escaped.
	htmlBody := draft.HTML
	if htmlBody == "" {
		htmlBody = `<div style="white-space:pre-wrap">` + html.EscapeString(draft.Text) + "</div>"
	}
	if draft.MailID == nil {
		return h.sync.Compose(ctx, account, draft.To, draft.Cc, draft.Subject, draft.Text, htmlBody, attachments)
	}
	mail, err := h.app.Repositories.Mail.Get(ctx, *draft.MailID)
	if err != nil {
		return err
	}
	return h.sync.Reply(ctx, account, mail, draft.To, draft.Cc, draft.Text, htmlBody, attachments)
}
