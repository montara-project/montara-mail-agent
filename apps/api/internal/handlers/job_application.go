package handlers

import (
	"errors"
	"html"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/llm"
	"montara-mail-agent/api/internal/mailai"
	"montara-mail-agent/api/internal/models"
)

// DraftApplication writes a job application from one of the user's CVs and a job post
// and queues it in the drafts queue. Nothing is sent: the user reviews it there.
func (h *emailAccountHandler) DraftApplication(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	account, err := h.account(c)
	if err != nil {
		return err
	}
	var body dtos.JobApplicationBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	jobPost := strings.TrimSpace(body.JobPost)
	if jobPost == "" {
		return apperr.New(apperr.KindBadRequest, "paste the job post first")
	}
	resumeID, err := uuid.Parse(body.ResumeID)
	if err != nil {
		return apperr.New(apperr.KindBadRequest, "invalid CV id")
	}
	// Only the caller's own CV is ever found.
	resume, err := h.app.Repositories.Resume.Get(c.Context(), uid, resumeID)
	if err != nil {
		return err
	}
	name, err := h.app.Repositories.User.Name(c.Context(), uid)
	if err != nil {
		return err
	}
	bot, err := orgBot(c, h.app, account.OrganizationID, body.AgentBotID)
	if err != nil {
		return err
	}
	client, err := h.app.LLMFor(c.Context(), account.OrganizationID, uid)
	if err != nil {
		return err
	}

	subject, text, err := mailai.WriteApplication(c.Context(), client, bot, mailai.Application{
		Name: name, Resume: resume.Content, JobPost: jobPost, Notes: strings.TrimSpace(body.Notes),
	})
	if errors.Is(err, llm.ErrRefused) {
		return apperr.New(apperr.KindBadRequest, "the AI declined this job post")
	}
	if err != nil {
		h.app.Logger.Error("job application: model call failed", "error", err)
		return apperr.New(apperr.KindBadGateway, "AI job application failed, try again")
	}

	draft := models.AgentDraft{
		OrganizationID: account.OrganizationID,
		EmailAccountID: account.ID,
		To:             []string{body.To},
		Subject:        subject,
		Text:           text,
		HTML:           paragraphs(text),
		CreatedBy:      &uid,
		ResumeID:       &resume.ID,
	}
	if bot != nil {
		draft.AgentBotID = &bot.ID
	}
	if err := h.app.Repositories.Agent.InsertDraft(c.Context(), &draft); err != nil {
		return err
	}
	return dtos.Created(c, draft, "draft ready for review")
}

// paragraphs is plain text as HTML: a paragraph per blank line, so the editor
// and the recipient's mail app both keep the breaks.
func paragraphs(text string) string {
	var out strings.Builder
	for _, block := range strings.Split(text, "\n\n") {
		if block = strings.TrimSpace(block); block != "" {
			out.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(block), "\n", "<br>") + "</p>")
		}
	}
	return out.String()
}
