DROP TABLE IF EXISTS "mail_cursors";
ALTER TABLE "email_accounts" DROP COLUMN IF EXISTS "prune_days";
ALTER TABLE "organizations" DROP COLUMN IF EXISTS "prune_days";
