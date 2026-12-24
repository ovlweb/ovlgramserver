CREATE TABLE hosting_policy(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),approval boolean NOT NULL DEFAULT false);
INSERT INTO hosting_policy DEFAULT VALUES;
CREATE TABLE hosting_access(user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,state text NOT NULL CHECK(state IN ('pending','allowed','blocked')),quota_mb int NOT NULL DEFAULT 4 CHECK(quota_mb BETWEEN 1 AND 16));
ALTER TABLE hosted_bots ADD COLUMN used_bytes bigint NOT NULL DEFAULT 0,ADD COLUMN has_app boolean NOT NULL DEFAULT false;
UPDATE hosted_bots SET used_bytes=octet_length(program::text);
CREATE TABLE hosted_files(bot_id bigint REFERENCES hosted_bots(bot_id) ON DELETE CASCADE,path text NOT NULL,content bytea NOT NULL,PRIMARY KEY(bot_id,path));
CREATE TABLE mildly_profiles(user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,settings jsonb NOT NULL);
UPDATE users SET first_name='Mildly' WHERE id=1250000007 AND lower(first_name)='chatbot';
