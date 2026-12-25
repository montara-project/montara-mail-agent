-- Without created_by a waiting application would read as a reply whose mail is
-- gone, which can never be sent. Sent and discarded ones stay as history.
DELETE FROM "agent_drafts" WHERE "created_by" IS NOT NULL AND "status" = 'pending';
DROP INDEX IF EXISTS idx_agent_drafts_resume_id;
DROP INDEX IF EXISTS idx_agent_drafts_created_by;
ALTER TABLE "agent_drafts" DROP COLUMN IF EXISTS "resume_id";
ALTER TABLE "agent_drafts" DROP COLUMN IF EXISTS "created_by";
DROP TABLE IF EXISTS "resumes";
