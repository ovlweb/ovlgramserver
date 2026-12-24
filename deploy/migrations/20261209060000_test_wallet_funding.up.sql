ALTER TABLE public.test_wallet_credits
    ADD COLUMN source text NOT NULL DEFAULT 'admin' CHECK (source IN ('admin','stars','crypto')),
    ADD COLUMN payment_amount bigint CHECK (payment_amount > 0),
    ADD CONSTRAINT test_wallet_credits_payment_check CHECK ((source = 'admin') = (payment_amount IS NULL));

CREATE OR REPLACE VIEW public.test_wallet_ledger AS
SELECT 'local:' || sender_id || ':' || request_id AS id, sender_id, recipient_id, amount, created_at,
       NULL::text AS actor, NULL::text AS reason, NULL::text AS username, 'transfer'::text AS source
FROM public.test_wallet_transfers
UNION ALL
SELECT 'credit:' || command_id, NULL::bigint, recipient_id, amount, created_at, actor, reason, username, source
FROM public.test_wallet_credits;

CREATE TABLE public.test_wallet_crypto_accounts (
    user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    chain_id bigint NOT NULL CHECK (chain_id > 0),
    token text NOT NULL,
    address text NOT NULL,
    derivation_index bigint GENERATED ALWAYS AS IDENTITY,
    first_block bigint NOT NULL CHECK (first_block >= 0),
    PRIMARY KEY (user_id, chain_id, token),
    UNIQUE (chain_id, token, address),
    UNIQUE (derivation_index)
);

WITH updated AS (
    UPDATE public.bots
    SET commands=commands || '[{"command":"buy","description":"add Test GRAM to your wallet"}]'::jsonb
    WHERE bot_user_id=1250000018 AND owner_user_id=1250000018
      AND NOT commands @> '[{"command":"buy"}]'::jsonb
    RETURNING bot_user_id
)
UPDATE public.users SET bot_info_version=bot_info_version+1 WHERE id IN (SELECT bot_user_id FROM updated);
