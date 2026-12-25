package repositories

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/models"
)

// ResumeRepository stores the users' CVs. Every query names the owner, so one
// user never reaches another's.
type ResumeRepository struct {
	BaseRepository
}

const resumeColumns = `id, created_at, updated_at, user_id, name, file_name, content_type, octet_length(file)`

func resumeFields(m *models.Resume) []any {
	return []any{&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.UserID, &m.Name, &m.FileName, &m.ContentType, &m.FileSize}
}

// List returns a user's CVs without their content, most recent first.
func (r *ResumeRepository) List(ctx context.Context, userID uuid.UUID) ([]models.Resume, error) {
	rows, err := r.queryContext(ctx, `SELECT `+resumeColumns+` FROM resumes WHERE user_id = $1 ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, func(row rowScanner) (models.Resume, error) {
		var m models.Resume
		return m, row.Scan(resumeFields(&m)...)
	})
}

// Get returns one CV with its content.
func (r *ResumeRepository) Get(ctx context.Context, userID, id uuid.UUID) (models.Resume, error) {
	var m models.Resume
	err := r.queryRowContext(ctx, `SELECT `+resumeColumns+`, content FROM resumes WHERE id = $1 AND user_id = $2`, id, userID).
		Scan(append(resumeFields(&m), &m.Content)...)
	return m, translateNotFound("resumes", err)
}

// File returns the uploaded file with the name and type to serve it as.
func (r *ResumeRepository) File(ctx context.Context, userID, id uuid.UUID) (name, contentType string, file []byte, err error) {
	err = r.queryRowContext(ctx, `SELECT file_name, content_type, file FROM resumes WHERE id = $1 AND user_id = $2`, id, userID).
		Scan(&name, &contentType, &file)
	return name, contentType, file, translateNotFound("resumes", err)
}

// Insert saves an uploaded CV, unless the user has limit of them already.
// ponytail: two uploads at the same moment can end one over the limit; lock
// the user's row if the limit ever has to be exact.
func (r *ResumeRepository) Insert(ctx context.Context, m *models.Resume, file []byte, limit int) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	err = r.queryRowContext(ctx, `
		INSERT INTO resumes (id, user_id, name, content, file_name, content_type, file)
		SELECT $1, $2, $3, $4, $5, $6, $7 WHERE (SELECT count(*) FROM resumes WHERE user_id = $2) < $8
		RETURNING `+resumeColumns,
		id, m.UserID, m.Name, m.Content, m.FileName, m.ContentType, file, limit,
	).Scan(resumeFields(m)...)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.KindConflict, "you can keep at most %d CVs, delete one first", limit)
	}
	return err
}

// Update saves a CV's name and corrected content.
func (r *ResumeRepository) Update(ctx context.Context, userID, id uuid.UUID, name, content string) (models.Resume, error) {
	var m models.Resume
	err := r.queryRowContext(ctx, `
		UPDATE resumes SET name = $3, content = $4, updated_at = now() WHERE id = $1 AND user_id = $2
		RETURNING `+resumeColumns+`, content`,
		id, userID, name, content,
	).Scan(append(resumeFields(&m), &m.Content)...)
	return m, translateNotFound("resumes", err)
}

// Delete removes a CV and its file. Drafts written from it stay.
func (r *ResumeRepository) Delete(ctx context.Context, userID, id uuid.UUID) error {
	res, err := r.execContext(ctx, `DELETE FROM resumes WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	return requireAffected(res, "resume")
}
