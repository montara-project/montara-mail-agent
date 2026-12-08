-- One automated draft per mail: several API replicas running the auto-drafter
-- at once must not queue the same reply twice. The oldest draft of a mail
-- keeps it; later duplicates keep their text but let go of the mail, so the
-- index can be built.
UPDATE "agent_drafts" d SET "mail_id" = NULL
WHERE d."mail_id" IS NOT NULL AND EXISTS (
  SELECT 1 FROM "agent_drafts" o
  WHERE o."mail_id" = d."mail_id" AND (o."created_at", o."id") < (d."created_at", d."id")
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_agent_drafts_mail
  ON "agent_drafts" ("mail_id") WHERE "mail_id" IS NOT NULL;

-- The sync's per-run lookups: mail still missing its HTML part, inbox mail
-- not yet classified, and unread counts.
CREATE INDEX IF NOT EXISTS idx_mails_missing_html
  ON "mails" ("email_account_id", "folder") WHERE "body_html" IS NULL;
CREATE INDEX IF NOT EXISTS idx_mails_unclassified
  ON "mails" ("email_account_id", "folder") WHERE "importance" IS NULL;
CREATE INDEX IF NOT EXISTS idx_mails_unread
  ON "mails" ("email_account_id", "folder") WHERE NOT "is_read";
