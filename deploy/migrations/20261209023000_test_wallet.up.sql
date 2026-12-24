CREATE TABLE public.test_wallets (
    user_id bigint PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
    address text NOT NULL UNIQUE DEFAULT ('owpg-test:' || replace(gen_random_uuid()::text, '-', '')),
    balance bigint NOT NULL DEFAULT 10000000000 CHECK (balance >= 0)
);

CREATE TABLE public.test_wallet_transfers (
    sender_id bigint NOT NULL REFERENCES public.test_wallets(user_id) ON DELETE CASCADE,
    request_id uuid NOT NULL,
    recipient_id bigint NOT NULL REFERENCES public.test_wallets(user_id) ON DELETE CASCADE,
    amount bigint NOT NULL CHECK (amount > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (sender_id, request_id),
    CHECK (sender_id <> recipient_id)
);
CREATE INDEX test_wallet_transfers_recipient_idx ON public.test_wallet_transfers (recipient_id, created_at DESC);

CREATE TABLE public.test_wallet_numbers (
    number text PRIMARY KEY CHECK (number ~ '^[0-9]{8}$'),
    owner_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    minted_by text NOT NULL,
    minted_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX test_wallet_numbers_owner_idx ON public.test_wallet_numbers (owner_id, number);

-- The bot has a server-generated token for Web App init-data signatures.
-- Avoid taking over an existing account or username.
INSERT INTO public.users (id, access_hash, phone, first_name, username, is_bot, bot_info_version, about)
VALUES (1250000018, 6277250078032901641, '', 'Fragment Wallet', 'fragmentwalletbot', true, 1,
        'OwpenGram test wallet and collectibles.')
ON CONFLICT DO NOTHING;

INSERT INTO public.peer_usernames (username_lower, username, peer_type, peer_id, active, editable, sort_order, updated_at)
SELECT 'fragmentwalletbot', 'fragmentwalletbot', 'user', id, true, false, 0, now()
FROM public.users WHERE id = 1250000018 AND username = 'fragmentwalletbot' AND is_bot
ON CONFLICT DO NOTHING;

INSERT INTO public.bots (bot_user_id, owner_user_id, token_secret, description, bot_nochats, commands)
SELECT peer_id, peer_id, replace(gen_random_uuid()::text, '-', ''),
       'Open Wallet to send server-only test credits or view local collectibles.', true,
       '[{"command":"start","description":"open your test wallet"}]'::jsonb
FROM public.peer_usernames WHERE username_lower = 'fragmentwalletbot' AND peer_id = 1250000018
ON CONFLICT DO NOTHING;
