package repositories

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
)

// MailRepository manages mail synced from IMAP.
type MailRepository struct {
	BaseRepository
}

const mailColumns = `
	id, created_at, updated_at, email_account_id, folder, uid_validity, uid, message_id,
	from_name, from_email, "to", cc, subject, body, body_html, received_at, is_read, is_starred,
	importance, importance_by, summary`

// mailListColumns swaps the body for a 200-character, one-line teaser and
// leaves the HTML and the summary out. Newsletters pad their preview text with
// invisible characters and non-breaking spaces; those go too, or the list
// shows a line of blank filler.
const mailListColumns = `
	id, created_at, updated_at, email_account_id, folder, uid_validity, uid, message_id,
	from_name, from_email, "to", cc, subject, ` + mailTeaser + `, NULL, received_at, is_read, is_starred,
	importance, importance_by, NULL`

// mailTeaser strips soft hyphens, zero-width characters and the combining
// grapheme joiner (U+200D stays, it joins emoji), then folds every run of
// whitespace, non-breaking spaces included, into one space. Only the body's
// head is scanned: the regexes need not walk a whole (up to 512 KB) body for
// 200 characters.
const mailTeaser = `left(btrim(regexp_replace(regexp_replace(left(body, 2000),
	'[\u00ad\u034f\u200b\u200c\u2060\ufeff]', '', 'g'),
	'[\s\u00a0\u2007\u202f]+', ' ', 'g')), 200)`

func scanMail(row rowScanner) (models.Mail, error) {
	var m models.Mail
	var to, cc []byte
	err := row.Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.EmailAccountID, &m.Folder, &m.UIDValidity, &m.UID, &m.MessageID,
		&m.FromName, &m.FromEmail, &to, &cc, &m.Subject, &m.Body, &m.BodyHTML, &m.ReceivedAt, &m.IsRead, &m.IsStarred,
		&m.Importance, &m.ImportanceBy, &m.Summary)
	if err != nil {
		return m, translateNotFound("mails", err)
	}
	if err := json.Unmarshal(to, &m.To); err != nil {
		return m, err
	}
	return m, json.Unmarshal(cc, &m.Cc)
}

// scanMailTeaser scans a mailListColumns row.
func scanMailTeaser(row rowScanner) (models.Mail, error) {
	m, err := scanMail(row)
	m.Teaser, m.Body = m.Body, ""
	return m, err
}

// DropStale removes a folder's mail synced under another UIDVALIDITY: the
// server renumbered the folder, so those uids no longer point at the same
// messages. The prune's cursor goes with them.
func (r *MailRepository) DropStale(ctx context.Context, accountID uuid.UUID, folder string, uidValidity uint32) error {
	_, err := r.execContext(ctx, `
		WITH cursors AS (
			DELETE FROM mail_cursors WHERE email_account_id = $1 AND folder = $2 AND uid_validity <> $3
		)
		DELETE FROM mails WHERE email_account_id = $1 AND folder = $2 AND uid_validity <> $3`,
		accountID, folder, uidValidity,
	)
	return err
}

// MaxUID returns the highest uid synced from a folder, pruned mail included, 0
// when none is.
func (r *MailRepository) MaxUID(ctx context.Context, accountID uuid.UUID, folder string) (uint32, error) {
	var uid uint32
	err := r.queryRowContext(ctx, `
		SELECT COALESCE(GREATEST(
			(SELECT max(uid) FROM mails WHERE email_account_id = $1 AND folder = $2),
			(SELECT uid FROM mail_cursors WHERE email_account_id = $1 AND folder = $2)
		), 0)`,
		accountID, folder,
	).Scan(&uid)
	return uid, err
}

// InsertMany stores newly synced mail, skipping messages already stored, so
// two overlapping syncs of one account are harmless.
func (r *MailRepository) InsertMany(ctx context.Context, mails []models.Mail) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, m := range mails {
		to, err := json.Marshal(m.To)
		if err != nil {
			return err
		}
		cc, err := json.Marshal(m.Cc)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mails (id, email_account_id, folder, uid_validity, uid, message_id, from_name, from_email,
				"to", cc, subject, body, body_html, received_at, is_read, is_starred)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			ON CONFLICT (email_account_id, folder, uid) DO NOTHING`,
			m.ID, m.EmailAccountID, m.Folder, m.UIDValidity, m.UID, m.MessageID, m.FromName, m.FromEmail,
			to, cc, m.Subject, m.Body, m.BodyHTML, m.ReceivedAt, m.IsRead, m.IsStarred,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MissingHTML returns up to limit uids of a folder's mail synced before the
// HTML part was kept, newest first.
func (r *MailRepository) MissingHTML(ctx context.Context, accountID uuid.UUID, folder string, limit int) ([]int64, error) {
	rows, err := r.queryContext(ctx, `
		SELECT uid FROM mails
		WHERE email_account_id = $1 AND folder = $2 AND body_html IS NULL
		ORDER BY uid DESC
		LIMIT $3`,
		accountID, folder, limit,
	)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, func(row rowScanner) (int64, error) {
		var uid int64
		return uid, row.Scan(&uid)
	})
}

// SetBodies replaces the bodies of one synced mail.
func (r *MailRepository) SetBodies(ctx context.Context, accountID uuid.UUID, folder string, uid uint32, body, bodyHTML string) error {
	_, err := r.execContext(ctx, `
		UPDATE mails SET body = $4, body_html = $5, updated_at = now()
		WHERE email_account_id = $1 AND folder = $2 AND uid = $3`,
		accountID, folder, uid, body, bodyHTML,
	)
	return err
}

// MarkNoHTML records "no HTML part" on the given uids still missing one, so
// messages the server no longer returns are not asked for again.
func (r *MailRepository) MarkNoHTML(ctx context.Context, accountID uuid.UUID, folder string, uids []int64) error {
	_, err := r.execContext(ctx, `
		UPDATE mails SET body_html = ''
		WHERE email_account_id = $1 AND folder = $2 AND uid = ANY($3) AND body_html IS NULL`,
		accountID, folder, uids,
	)
	return err
}

// MailListParams are the list controls plus the folder, importance and
// unread filters.
type MailListParams struct {
	ListParams
	Folder     string
	Importance string
	Unread     bool
}

func mailFilters(accountID uuid.UUID, p MailListParams) *whereBuilder {
	w := newWhere("TRUE")
	w.add(`email_account_id = $%d`, accountID)
	return addMailFilters(w, p)
}

// organizationMails scopes a query to the mail of every account of an organization.
const organizationMails = `email_account_id IN (SELECT id FROM email_accounts WHERE organization_id = $%d)`

func organizationMailFilters(organizationID uuid.UUID, p MailListParams) *whereBuilder {
	w := newWhere("TRUE")
	w.add(organizationMails, organizationID)
	return addMailFilters(w, p)
}

func addMailFilters(w *whereBuilder, p MailListParams) *whereBuilder {
	w.add(`folder = $%d`, p.Folder)
	if p.Importance != "" {
		w.add(`importance = $%d`, p.Importance)
	}
	if p.Unread {
		w.add(`is_read = $%d`, false)
	}
	w.search(p.Search, "from_name", "from_email", "subject")
	return w
}

// List returns one page of a folder's mail, newest first, with teasers
// instead of bodies.
func (r *MailRepository) List(ctx context.Context, accountID uuid.UUID, p MailListParams) ([]models.Mail, error) {
	return r.list(ctx, mailFilters(accountID, p), p)
}

// ListByOrganization is List over every account of an organization.
// ponytail: sorts the folder's rows of all its accounts per request, since the
// (account, folder, received_at) index is ordered per account. Add
// keyset pagination if a large organization's inbox gets slow.
func (r *MailRepository) ListByOrganization(ctx context.Context, organizationID uuid.UUID, p MailListParams) ([]models.Mail, error) {
	return r.list(ctx, organizationMailFilters(organizationID, p), p)
}

// list builds the teasers outside the page's subquery. Otherwise a query that
// must sort computes them for every row it sorts, not just the page: 2s against
// 8ms over 9,000 mails.
func (r *MailRepository) list(ctx context.Context, w *whereBuilder, p MailListParams) ([]models.Mail, error) {
	where, args, limit, offset := w.page(p.ListParams)
	query := fmt.Sprintf(`
		SELECT %s FROM (
			SELECT * FROM mails
			WHERE %s
			ORDER BY received_at DESC, id DESC
			LIMIT $%d OFFSET $%d
		) page
		ORDER BY received_at DESC, id DESC`,
		mailListColumns, where, limit, offset)

	rows, err := r.queryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanMailTeaser)
}

// Count returns how many mails match the List filters.
func (r *MailRepository) Count(ctx context.Context, accountID uuid.UUID, p MailListParams) (int64, error) {
	return r.countRows(ctx, "mails", mailFilters(accountID, p))
}

// CountByOrganization returns how many mails match the ListByOrganization filters.
func (r *MailRepository) CountByOrganization(ctx context.Context, organizationID uuid.UUID, p MailListParams) (int64, error) {
	return r.countRows(ctx, "mails", organizationMailFilters(organizationID, p))
}

// Unread returns how many mails of a folder are unread.
func (r *MailRepository) Unread(ctx context.Context, accountID uuid.UUID, folder string) (int64, error) {
	var n int64
	err := r.queryRowContext(ctx, `
		SELECT count(*) FROM mails WHERE email_account_id = $1 AND folder = $2 AND NOT is_read`,
		accountID, folder,
	).Scan(&n)
	return n, err
}

// UnreadByOrganization returns how many mails of a folder are unread across an
// organization's accounts.
func (r *MailRepository) UnreadByOrganization(ctx context.Context, organizationID uuid.UUID, folder string) (int64, error) {
	var n int64
	err := r.queryRowContext(ctx, `
		SELECT count(*) FROM mails
		WHERE email_account_id IN (SELECT id FROM email_accounts WHERE organization_id = $1)
			AND folder = $2 AND NOT is_read`,
		organizationID, folder,
	).Scan(&n)
	return n, err
}

// Get returns one mail with its body.
func (r *MailRepository) Get(ctx context.Context, id uuid.UUID) (models.Mail, error) {
	return scanMail(r.queryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM mails WHERE id = $1`, mailColumns), id))
}

// OrganizationOf returns the organization a mail belongs to, through its account.
func (r *MailRepository) OrganizationOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	var organizationID uuid.UUID
	err := r.queryRowContext(ctx, `
		SELECT a.organization_id FROM mails m
		JOIN email_accounts a ON a.id = m.email_account_id
		WHERE m.id = $1`,
		id,
	).Scan(&organizationID)
	return organizationID, translateNotFound("mails", err)
}

// MailPatch holds the fields a user may change; nil leaves one as it is.
type MailPatch struct {
	IsRead     *bool
	IsStarred  *bool
	Importance *string
}

// Patch applies a user's changes. Setting the importance marks it as the
// user's, so the AI never overwrites it.
func (r *MailRepository) Patch(ctx context.Context, id uuid.UUID, p MailPatch) error {
	res, err := r.execContext(ctx, `
		UPDATE mails
		SET is_read = COALESCE($2, is_read),
			is_starred = COALESCE($3, is_starred),
			importance = COALESCE($4, importance),
			importance_by = CASE WHEN $4::varchar IS NULL THEN importance_by ELSE $5 END,
			updated_at = now()
		WHERE id = $1`,
		id, p.IsRead, p.IsStarred, p.Importance, constant.ImportanceByUser,
	)
	if err != nil {
		return err
	}
	return requireAffected(res, "mail")
}

// Replace hands a moved mail's importance and summary to its copy in folder
// (uid there, as the sync stored it) and drops the old row. With uid 0 there
// is no copy to hand them to, and the old row just goes.
func (r *MailRepository) Replace(ctx context.Context, old models.Mail, folder string, uid uint32) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Read from the old row itself, not the caller's copy, which may predate
	// a summary or importance stored since.
	if uid != 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE mails AS copy
			SET importance = COALESCE(old.importance, copy.importance),
				importance_by = COALESCE(old.importance_by, copy.importance_by),
				summary = COALESCE(old.summary, copy.summary), updated_at = now()
			FROM mails AS old
			WHERE old.id = $4 AND copy.email_account_id = $1 AND copy.folder = $2 AND copy.uid = $3`,
			old.EmailAccountID, folder, uid, old.ID,
		); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mails WHERE id = $1`, old.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete removes one mail row.
func (r *MailRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res, err := r.execContext(ctx, `DELETE FROM mails WHERE id = $1`, id)
	if err != nil {
		return err
	}
	return requireAffected(res, "mail")
}

// Prune drops an account's synced mail older than it keeps it (its own
// prune_days, else its organization's) and returns how many went. The copies on
// the mail server stay. Unread, starred and important mail is kept, and so are
// drafts, sent mail, mail a pending agent draft answers and the newest uid of
// each folder.
//
// The highest uid dropped from each folder is stored for MaxUID, so the sync
// does not fetch the mail again.
func (r *MailRepository) Prune(ctx context.Context, accountID uuid.UUID) (int64, error) {
	var deleted int64
	err := r.queryRowContext(ctx, `
		WITH gone AS (
			DELETE FROM mails m
			USING email_accounts a JOIN organizations o ON o.id = a.organization_id
			WHERE m.email_account_id = a.id
				AND a.id = $1
				AND o.deleted_at IS NULL
				AND COALESCE(a.prune_days, o.prune_days, 0) > 0
				AND m.received_at < now() - make_interval(days => COALESCE(a.prune_days, o.prune_days))
				AND m.folder = ANY($2)
				AND m.is_read AND NOT m.is_starred
				AND m.importance IS DISTINCT FROM $3
				AND NOT EXISTS (SELECT 1 FROM agent_drafts d WHERE d.mail_id = m.id AND d.status = $4)
				AND m.uid < (
					SELECT max(n.uid) FROM mails n
					WHERE n.email_account_id = m.email_account_id AND n.folder = m.folder
				)
			RETURNING m.email_account_id, m.folder, m.uid_validity, m.uid
		), cursors AS (
			INSERT INTO mail_cursors (email_account_id, folder, uid_validity, uid)
			SELECT DISTINCT ON (folder) email_account_id, folder, uid_validity, uid
			FROM gone ORDER BY folder, uid DESC
			ON CONFLICT (email_account_id, folder) DO UPDATE
			SET uid_validity = EXCLUDED.uid_validity, uid = GREATEST(mail_cursors.uid, EXCLUDED.uid)
		)
		SELECT count(*) FROM gone`,
		accountID, constant.PruneFolders, constant.ImportanceImportant, models.AgentDraftPending,
	).Scan(&deleted)
	return deleted, err
}

// SetSummary caches a mail's AI summary.
func (r *MailRepository) SetSummary(ctx context.Context, id uuid.UUID, summary string) error {
	_, err := r.execContext(ctx, `UPDATE mails SET summary = $2, updated_at = now() WHERE id = $1`, id, summary)
	return err
}

// Unclassified returns up to limit inbox mails of an account that have no
// importance yet, newest first.
func (r *MailRepository) Unclassified(ctx context.Context, accountID uuid.UUID, limit int) ([]models.Mail, error) {
	rows, err := r.queryContext(ctx, fmt.Sprintf(`
		SELECT %s FROM mails
		WHERE email_account_id = $1 AND folder = $2 AND importance IS NULL
		ORDER BY received_at DESC
		LIMIT $3`, mailColumns),
		accountID, constant.FolderInbox, limit,
	)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanMail)
}

// ReplaceAIImportance labels a mail as the AI's even over a label the user
// set: the user asked for it by running the organize skill on that mail.
func (r *MailRepository) ReplaceAIImportance(ctx context.Context, id uuid.UUID, importance string) error {
	_, err := r.execContext(ctx, `
		UPDATE mails SET importance = $2, importance_by = $3, updated_at = now() WHERE id = $1`,
		id, importance, constant.ImportanceByAI,
	)
	return err
}

// SetAIImportance stores the AI's classification unless the user already
// chose one.
func (r *MailRepository) SetAIImportance(ctx context.Context, id uuid.UUID, importance string) error {
	_, err := r.execContext(ctx, `
		UPDATE mails SET importance = $2, importance_by = $3, updated_at = now()
		WHERE id = $1 AND importance_by IS DISTINCT FROM $4`,
		id, importance, constant.ImportanceByAI, constant.ImportanceByUser,
	)
	return err
}
