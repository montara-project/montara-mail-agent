package models

import "github.com/google/uuid"

// Resume is a CV the user uploaded. Content is its text as Markdown, which the
// user may correct; the file itself is only read to download or attach it.
type Resume struct {
	Base
	UserID      uuid.UUID `db:"user_id" json:"-"`
	Name        string    `db:"name" json:"name"`
	Content     string    `db:"content" json:"content,omitempty"`
	FileName    string    `db:"file_name" json:"file_name"`
	ContentType string    `db:"content_type" json:"content_type"`
	FileSize    int       `db:"-" json:"file_size"`
}
