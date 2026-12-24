ALTER TABLE hosted_bots DROP COLUMN bundled;
UPDATE hosting_access SET quota_mb=16 WHERE quota_mb>16;
ALTER TABLE hosting_access DROP CONSTRAINT hosting_access_quota_mb_check,
 ADD CONSTRAINT hosting_access_quota_mb_check CHECK(quota_mb BETWEEN 1 AND 16);
