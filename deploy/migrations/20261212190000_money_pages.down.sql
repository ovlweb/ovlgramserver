DROP TRIGGER reset_personal_page ON collectible_usernames;
DROP FUNCTION clear_personal_page();
DROP TABLE personal_editors,personal_pages;
ALTER TABLE test_wallets DROP COLUMN send_key, DROP COLUMN activated, ALTER COLUMN balance SET DEFAULT 10000000000;
DELETE FROM peer_usernames WHERE peer_type='user' AND peer_id=1250000020 AND username_lower='personalise';
DELETE FROM bots WHERE bot_user_id=1250000020 AND owner_user_id=1250000020;
DELETE FROM users WHERE id=1250000020 AND username='personalise' AND is_bot;
