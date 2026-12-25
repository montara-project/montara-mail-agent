-- The CVs a user uploaded. Job application emails are drafted from content,
-- the file's text as Markdown; file is what they uploaded, attached on sending.
CREATE TABLE IF NOT EXISTS "resumes" (
  "id" UUID PRIMARY KEY,
  "created_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
  "updated_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
  "user_id" UUID NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
  "name" TEXT NOT NULL,
  "content" TEXT NOT NULL,
  "file_name" TEXT NOT NULL,
  "content_type" TEXT NOT NULL,
  "file" BYTEA NOT NULL
);
-- PDF and DOCX are compressed already.
ALTER TABLE "resumes" ALTER COLUMN "file" SET STORAGE EXTERNAL;
CREATE INDEX IF NOT EXISTS idx_resumes_user_id ON "resumes" ("user_id", "created_at" DESC);

-- Who asked for the draft: set on a job application, NULL on a reply the
-- automation queued. An application is written from its author's CV, so it is
-- deleted with their account. Deleting only the CV keeps the draft.
ALTER TABLE "agent_drafts" ADD COLUMN IF NOT EXISTS "created_by" UUID
  REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "agent_drafts" ADD COLUMN IF NOT EXISTS "resume_id" UUID
  REFERENCES "resumes" ("id") ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_agent_drafts_created_by
  ON "agent_drafts" ("created_by") WHERE "created_by" IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_agent_drafts_resume_id
  ON "agent_drafts" ("resume_id") WHERE "resume_id" IS NOT NULL;
