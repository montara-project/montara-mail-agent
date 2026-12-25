package dtos

import "montara-mail-agent/api/internal/lib/validator"

// maxJobPostLen is about 5k tokens, like MaxResumeLen.
const maxJobPostLen = 20000

// JobApplicationBody asks for the draft of a job application: the recruiter's
// address, the CV it is written from, the job post as text, what the applicant
// wants said, and the persona that writes it.
type JobApplicationBody struct {
	To         string `json:"to"`
	ResumeID   string `json:"resume_id"`
	JobPost    string `json:"job_post"`
	Notes      string `json:"notes"`
	AgentBotID string `json:"agent_bot_id"`
}

func (dto JobApplicationBody) Validate(v *validator.MapValidator) {
	v.Field("to").Required().String().MaxLen(maxEmailLen).Regex(emailPattern)
	v.Field("resume_id").Required().Regex(uuidPattern)
	v.Field("job_post").Required().String().MaxLen(maxJobPostLen)
	v.Field("notes").String().MaxLen(2000)
	v.Field("agent_bot_id").Regex(optionalUUID)
}
