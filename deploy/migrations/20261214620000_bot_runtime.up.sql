ALTER TABLE hosting_access ADD COLUMN run_code boolean NOT NULL DEFAULT false, ADD COLUMN cpu_seconds integer NOT NULL DEFAULT 2 CHECK(cpu_seconds BETWEEN 1 AND 5), ADD COLUMN ram_mb integer NOT NULL DEFAULT 384 CHECK(ram_mb BETWEEN 320 AND 768);
CREATE TABLE hosted_sources(bot_id bigint PRIMARY KEY REFERENCES hosted_bots(bot_id) ON DELETE CASCADE,archive bytea NOT NULL);
CREATE TABLE custom_bot_copy(bot_id bigint PRIMARY KEY REFERENCES bots(bot_user_id) ON DELETE CASCADE);
UPDATE users SET first_name='OWallet' WHERE id=1250000018 AND first_name='Fragment Wallet';
