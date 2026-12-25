-- How many days synced mail stays before the daily prune drops it from here
-- (never from the mail server). An organization's NULL is off. A mailbox's
-- NULL follows its organization, and its 0 is never.
ALTER TABLE "organizations" ADD COLUMN IF NOT EXISTS "prune_days" INTEGER
  CONSTRAINT ck_organizations_prune_days CHECK ("prune_days" BETWEEN 1 AND 3650);
ALTER TABLE "email_accounts" ADD COLUMN IF NOT EXISTS "prune_days" INTEGER
  CONSTRAINT ck_email_accounts_prune_days CHECK ("prune_days" BETWEEN 0 AND 3650);

-- The highest uid the prune dropped from each folder. The sync continues after
-- the highest uid it knows, so without this it would fetch the pruned mail
-- again once the folder's remaining newer mail is moved or deleted.
CREATE TABLE IF NOT EXISTS "mail_cursors" (
  "email_account_id" UUID NOT NULL REFERENCES "email_accounts" ("id") ON DELETE CASCADE,
  "folder" VARCHAR NOT NULL,
  "uid_validity" BIGINT NOT NULL,
  "uid" BIGINT NOT NULL,
  PRIMARY KEY ("email_account_id", "folder")
);
