package dtos

import "montara-mail-agent/api/internal/lib/validator"

// What a user's CVs may take up. MaxResumeLen, about 5k tokens, bounds what an
// application is written from. MaxResumeBytes is also the limit of the
// converter (apps/markitdown/server.py).
const (
	MaxResumes       = 10
	MaxResumeBytes   = 5 << 20
	MaxResumeLen     = 20000
	MaxResumeNameLen = 200
)

// ResumeBody renames a CV and corrects its text, which is Markdown.
type ResumeBody struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

func (dto ResumeBody) Validate(v *validator.MapValidator) {
	v.Field("name").Required().String().MaxLen(MaxResumeNameLen)
	v.Field("content").Required().String().MaxLen(MaxResumeLen)
}
