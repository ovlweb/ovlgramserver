ALTER TABLE hosting_policy ADD COLUMN frozen_mode text NOT NULL DEFAULT 'inherit', ADD COLUMN bundle_mode text NOT NULL DEFAULT 'inherit' CHECK(bundle_mode IN ('inherit','request','all','closed','off'));
ALTER TABLE hosting_access ADD COLUMN bundle_state text NOT NULL DEFAULT 'request' CHECK(bundle_state IN ('request','pending','allowed','blocked'));
UPDATE hosting_access SET bundle_state='allowed' WHERE run_code AND state='allowed';
