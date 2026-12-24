-- Existing rows already received the old automatic opening grant.
ALTER TABLE test_wallets ALTER COLUMN balance SET DEFAULT 0,
 ADD COLUMN activated boolean NOT NULL DEFAULT true;
ALTER TABLE test_wallets ALTER COLUMN activated SET DEFAULT false;

CREATE TABLE personal_pages (
 asset_id bigint PRIMARY KEY REFERENCES collectible_usernames(id) ON DELETE CASCADE,
 owner_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 page jsonb NOT NULL
);
CREATE TABLE personal_editors (
 asset_id bigint REFERENCES collectible_usernames(id) ON DELETE CASCADE,
 owner_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 editor_id bigint REFERENCES users(id) ON DELETE CASCADE,
 PRIMARY KEY(asset_id,editor_id)
);
CREATE FUNCTION clear_personal_page() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM personal_pages WHERE asset_id=OLD.id;
 DELETE FROM personal_editors WHERE asset_id=OLD.id;
 RETURN NEW;
END $$;
CREATE TRIGGER reset_personal_page AFTER UPDATE OF owner_peer_type,owner_peer_id,status ON collectible_usernames
FOR EACH ROW WHEN ((OLD.owner_peer_type,OLD.owner_peer_id,OLD.status) IS DISTINCT FROM (NEW.owner_peer_type,NEW.owner_peer_id,NEW.status))
EXECUTE FUNCTION clear_personal_page();
INSERT INTO public.users (id, access_hash, phone, first_name, username, is_bot, bot_info_version, about)
VALUES (1250000020, 7384260134824302171, '', 'Personalise', 'personalise', true, 1,
        'Design the public page for your collectible username.')
ON CONFLICT DO NOTHING;

INSERT INTO public.peer_usernames (username_lower, username, peer_type, peer_id, active, editable, sort_order, updated_at)
SELECT 'personalise', 'personalise', 'user', id, true, false, 0, now()
FROM public.users WHERE id = 1250000020 AND username = 'personalise' AND is_bot
ON CONFLICT DO NOTHING;

INSERT INTO public.bots (bot_user_id, owner_user_id, token_secret, description, bot_nochats, commands)
SELECT peer_id, peer_id, replace(gen_random_uuid()::text, '-', ''),
       'Manage public links and personalise your minted username.', true,
       '[{"command":"start","description":"design a page"}]'::jsonb
FROM public.peer_usernames WHERE username_lower = 'personalise' AND peer_id = 1250000020
ON CONFLICT DO NOTHING;
ALTER TABLE test_wallets ADD COLUMN send_key bytea CHECK (octet_length(send_key)=32);
