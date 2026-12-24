ALTER TABLE hosting_access DROP CONSTRAINT hosting_access_quota_mb_check,
 ADD CONSTRAINT hosting_access_quota_mb_check CHECK(quota_mb BETWEEN 1 AND 1024);
ALTER TABLE hosted_bots ADD COLUMN bundled boolean NOT NULL DEFAULT false;
UPDATE hosted_bots SET bundled=true WHERE has_app OR EXISTS(SELECT 1 FROM hosted_sources s WHERE s.bot_id=hosted_bots.bot_id);
