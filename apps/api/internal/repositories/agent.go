package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
)

// nullString maps an empty string to SQL NULL.
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullUUID maps the zero UUID to SQL NULL.
func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

// AgentRepository manages the copilot's data: conversations and their
// messages, the outbound actions waiting for approval, and the background
// automation's drafts (see migration 0010).
type AgentRepository struct {
	BaseRepository
}

const agentConversationColumns = `id, created_at, updated_at, organization_id, user_id, email_account_id, title`

func scanAgentConversation(row rowScanner) (models.AgentConversation, error) {
	var c models.AgentConversation
	err := row.Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt, &c.OrganizationID, &c.UserID, &c.EmailAccountID, &c.Title)
	return c, translateNotFound("agent_conversations", err)
}

// CreateConversation stores a new conversation, returning it with its
// timestamps re-read.
func (r *AgentRepository) CreateConversation(ctx context.Context, c *models.AgentConversation) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	c.ID = id
	if _, err := r.execContext(ctx, `
		INSERT INTO agent_conversations (id, organization_id, user_id, email_account_id, title)
		VALUES ($1, $2, $3, $4, $5)`,
		c.ID, c.OrganizationID, c.UserID, c.EmailAccountID, c.Title,
	); err != nil {
		return err
	}
	read, err := r.Conversation(ctx, c.ID)
	if err != nil {
		return err
	}
	*c = read
	return nil
}

// Conversation returns one conversation by id.
func (r *AgentRepository) Conversation(ctx context.Context, id uuid.UUID) (models.AgentConversation, error) {
	query := `SELECT ` + agentConversationColumns + ` FROM agent_conversations WHERE id = $1`
	return scanAgentConversation(r.queryRowContext(ctx, query, id))
}

// Conversations lists a user's conversations in an organization, most recent
// first.
func (r *AgentRepository) Conversations(ctx context.Context, orgID, userID uuid.UUID, limit int) ([]models.AgentConversation, error) {
	rows, err := r.queryContext(ctx, `
		SELECT `+agentConversationColumns+` FROM agent_conversations
		WHERE organization_id = $1 AND user_id = $2
		ORDER BY updated_at DESC LIMIT $3`,
		orgID, userID, limit,
	)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanAgentConversation)
}

// ConversationTitled returns a user's oldest conversation over one mailbox
// with this title.
func (r *AgentRepository) ConversationTitled(ctx context.Context, orgID, userID, accountID uuid.UUID, title string) (models.AgentConversation, error) {
	query := `SELECT ` + agentConversationColumns + ` FROM agent_conversations
		WHERE organization_id = $1 AND user_id = $2 AND email_account_id = $3 AND title = $4
		ORDER BY created_at LIMIT 1`
	return scanAgentConversation(r.queryRowContext(ctx, query, orgID, userID, accountID, title))
}

// TouchConversation moves a conversation to the top of the recent list.
func (r *AgentRepository) TouchConversation(ctx context.Context, id uuid.UUID) error {
	_, err := r.execContext(ctx, `UPDATE agent_conversations SET updated_at = now() WHERE id = $1`, id)
	return err
}

// DeleteConversation removes a conversation and, through the foreign keys,
// its messages and actions.
func (r *AgentRepository) DeleteConversation(ctx context.Context, id uuid.UUID) error {
	res, err := r.execContext(ctx, `DELETE FROM agent_conversations WHERE id = $1`, id)
	if err != nil {
		return err
	}
	return requireAffected(res, "conversation")
}

func scanAgentMessage(row rowScanner) (models.AgentMessage, error) {
	var m models.AgentMessage
	var payload []byte
	var toolName sql.NullString
	err := row.Scan(&m.ID, &m.CreatedAt, &m.ConversationID, &m.Role, &m.Content,
		&toolName, &payload, &m.TokensIn, &m.TokensOut)
	if err != nil {
		return m, translateNotFound("agent_messages", err)
	}
	m.ToolName = toolName.String
	if len(payload) > 0 {
		m.ToolPayload = payload
	}
	return m, nil
}

// InsertMessage stores one conversation row.
func (r *AgentRepository) InsertMessage(ctx context.Context, m *models.AgentMessage) error {
	if m.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		m.ID = id
	}
	_, err := r.execContext(ctx, `
		INSERT INTO agent_messages (id, conversation_id, role, content, tool_name, tool_payload, tokens_in, tokens_out)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		m.ID, m.ConversationID, m.Role, m.Content, nullString(m.ToolName), []byte(m.ToolPayload), m.TokensIn, m.TokensOut,
	)
	return err
}

// Messages returns a conversation's rows, oldest first, capped at the most
// recent limit.
func (r *AgentRepository) Messages(ctx context.Context, conversationID uuid.UUID, limit int) ([]models.AgentMessage, error) {
	rows, err := r.queryContext(ctx, `
		SELECT id, created_at, conversation_id, role, content, tool_name, tool_payload, tokens_in, tokens_out
		FROM (SELECT * FROM agent_messages WHERE conversation_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2) recent
		ORDER BY created_at, id`,
		conversationID, limit,
	)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanAgentMessage)
}

func scanAgentAction(row rowScanner) (models.AgentAction, error) {
	var a models.AgentAction
	var payload []byte
	var failure sql.NullString
	err := row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.ConversationID, &a.OrganizationID,
		&a.UserID, &a.Kind, &payload, &a.Status, &failure)
	if err != nil {
		return a, translateNotFound("agent_actions", err)
	}
	a.Error = failure.String
	a.Payload = payload
	return a, nil
}

// InsertAction stores a proposed outbound mail in the pending state.
func (r *AgentRepository) InsertAction(ctx context.Context, a *models.AgentAction) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	a.ID = id
	_, err = r.execContext(ctx, `
		INSERT INTO agent_actions (id, conversation_id, organization_id, user_id, kind, payload, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		a.ID, a.ConversationID, a.OrganizationID, a.UserID, a.Kind, []byte(a.Payload), models.AgentActionPending,
	)
	return err
}

// Action returns one action by id.
func (r *AgentRepository) Action(ctx context.Context, id uuid.UUID) (models.AgentAction, error) {
	query := `SELECT id, created_at, updated_at, conversation_id, organization_id, user_id, kind, payload, status, error
		FROM agent_actions WHERE id = $1`
	return scanAgentAction(r.queryRowContext(ctx, query, id))
}

// ClaimAction decides a pending action, approved or denied. Only one caller
// wins: a second click, or a second tab, finds it decided and gets a
// conflict instead of sending the mail again.
func (r *AgentRepository) ClaimAction(ctx context.Context, id uuid.UUID, status string) error {
	res, err := r.execContext(ctx, `
		UPDATE agent_actions SET status = $2, updated_at = now() WHERE id = $1 AND status = $3`,
		id, status, models.AgentActionPending,
	)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return apperr.New(apperr.KindConflict, "this proposal was already decided")
	}
	return nil
}

// SetActionStatus moves an action along its lifecycle, recording why a failed
// one failed.
func (r *AgentRepository) SetActionStatus(ctx context.Context, id uuid.UUID, status, errorMsg string) error {
	res, err := r.execContext(ctx, `
		UPDATE agent_actions SET status = $2, error = NULLIF($3, ''), updated_at = now() WHERE id = $1`,
		id, status, errorMsg,
	)
	if err != nil {
		return err
	}
	return requireAffected(res, "agent action")
}

// ActionsOf lists a conversation's actions, newest first.
func (r *AgentRepository) ActionsOf(ctx context.Context, conversationID uuid.UUID, limit int) ([]models.AgentAction, error) {
	rows, err := r.queryContext(ctx, `
		SELECT id, created_at, updated_at, conversation_id, organization_id, user_id, kind, payload, status, error
		FROM agent_actions WHERE conversation_id = $1
		ORDER BY created_at DESC LIMIT $2`,
		conversationID, limit,
	)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanAgentAction)
}

const agentDraftColumns = `id, created_at, updated_at, organization_id, email_account_id, mail_id, agent_bot_id, "to", cc, subject, text, html, status, decided_by, created_by, resume_id`

func scanAgentDraft(row rowScanner) (models.AgentDraft, error) {
	var d models.AgentDraft
	var to, cc []byte
	var html sql.NullString
	err := row.Scan(&d.ID, &d.CreatedAt, &d.UpdatedAt, &d.OrganizationID, &d.EmailAccountID,
		&d.MailID, &d.AgentBotID, &to, &cc, &d.Subject, &d.Text, &html, &d.Status, &d.DecidedBy, &d.CreatedBy, &d.ResumeID)
	if err != nil {
		return d, translateNotFound("agent_drafts", err)
	}
	if err := json.Unmarshal(to, &d.To); err != nil {
		return d, err
	}
	if len(cc) > 0 {
		if err := json.Unmarshal(cc, &d.Cc); err != nil {
			return d, err
		}
	}
	d.HTML = html.String
	return d, nil
}

// InsertDraft queues a drafted mail for review.
func (r *AgentRepository) InsertDraft(ctx context.Context, d *models.AgentDraft) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	d.ID = id
	to, err := json.Marshal(d.To)
	if err != nil {
		return err
	}
	cc, err := json.Marshal(d.Cc)
	if err != nil {
		return err
	}
	d.Status = models.AgentDraftPending
	return r.queryRowContext(ctx, `
		INSERT INTO agent_drafts (id, organization_id, email_account_id, mail_id, agent_bot_id, "to", cc, subject, text, html, status, created_by, resume_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING created_at, updated_at`,
		d.ID, d.OrganizationID, d.EmailAccountID, d.MailID, d.AgentBotID, to, cc, d.Subject, d.Text, nullString(d.HTML), d.Status, d.CreatedBy, d.ResumeID,
	).Scan(&d.CreatedAt, &d.UpdatedAt)
}

// Draft returns one draft by id.
func (r *AgentRepository) Draft(ctx context.Context, id uuid.UUID) (models.AgentDraft, error) {
	query := `SELECT ` + agentDraftColumns + ` FROM agent_drafts WHERE id = $1`
	return scanAgentDraft(r.queryRowContext(ctx, query, id))
}

// Drafts lists an organization's queue, most recent first, optionally filtered
// to one status (empty means every status). A pending draft shows only while
// its mail is still important and unread: once the user reads the mail, or it
// is no longer important, they are handling it themselves. Sent and discarded
// drafts stay as history, and a draft whose mail is gone stays too.
func (r *AgentRepository) Drafts(ctx context.Context, orgID uuid.UUID, status string, limit int) ([]models.AgentDraft, error) {
	query := `SELECT ` + agentDraftColumns + ` FROM agent_drafts d
		WHERE d.organization_id = $1 AND ($2 = '' OR d.status = $2)
			AND (d.status <> $4 OR d.mail_id IS NULL OR EXISTS (
				SELECT 1 FROM mails m WHERE m.id = d.mail_id AND m.importance = $5 AND NOT m.is_read))
		ORDER BY d.created_at DESC LIMIT $3`
	rows, err := r.queryContext(ctx, query, orgID, status, limit, models.AgentDraftPending, constant.ImportanceImportant)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanAgentDraft)
}

// SaveDraft writes a pending draft back: its edited text and recipients, and
// the status and decider when it is being decided. One statement, so what is
// stored is what was decided on. d.UpdatedAt is the version the changes were
// made to: when someone else saved since, theirs stays and this one conflicts.
func (r *AgentRepository) SaveDraft(ctx context.Context, d *models.AgentDraft) error {
	to, err := json.Marshal(d.To)
	if err != nil {
		return err
	}
	cc, err := json.Marshal(d.Cc)
	if err != nil {
		return err
	}
	err = r.queryRowContext(ctx, `
		UPDATE agent_drafts
		SET "to" = $2, cc = $3, subject = $4, text = $5, html = $6, status = $7, decided_by = $8, updated_at = now()
		WHERE id = $1 AND status = $9 AND updated_at = $10
		RETURNING updated_at`,
		d.ID, to, cc, d.Subject, d.Text, nullString(d.HTML), d.Status, d.DecidedBy, models.AgentDraftPending, d.UpdatedAt,
	).Scan(&d.UpdatedAt)
	// Only a pending draft changes, and it is decided only once: a second
	// approval would send the mail twice.
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.KindConflict, "this draft was changed or decided in the meantime, open it again")
	}
	return err
}

// ReopenDraft moves a draft back to pending when SMTP delivery fails so the
// user can see the failure and retry instead of leaving it stuck as sent.
func (r *AgentRepository) ReopenDraft(ctx context.Context, id uuid.UUID) error {
	_, err := r.execContext(ctx, `
		UPDATE agent_drafts SET status = $2, decided_by = NULL, updated_at = now()
		WHERE id = $1 AND status = $3`,
		id, models.AgentDraftPending, models.AgentDraftSent,
	)
	return err
}

// HasDraftForMail reports whether a mail already has a draft in any state,
// so the automation never proposes the same reply twice — a sent draft means
// the mail is answered, a pending one is waiting, a discarded one was
// already refused once.
func (r *AgentRepository) HasDraftForMail(ctx context.Context, mailID uuid.UUID) (bool, error) {
	var found bool
	err := r.queryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM agent_drafts WHERE mail_id = $1)`,
		mailID,
	).Scan(&found)
	return found, err
}

// CountDraftsCreatedSince counts the drafts the automation queued for an
// organization since a point in time, for its daily cap. Drafts a user asked
// for don't use the cap up.
func (r *AgentRepository) CountDraftsCreatedSince(ctx context.Context, orgID uuid.UUID, since time.Time) (int64, error) {
	var n int64
	err := r.queryRowContext(ctx, `
		SELECT COUNT(*) FROM agent_drafts
		WHERE organization_id = $1 AND created_at >= $2 AND created_by IS NULL`,
		orgID, since,
	).Scan(&n)
	return n, err
}
