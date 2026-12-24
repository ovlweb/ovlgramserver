CREATE TABLE public.test_wallet_credits (
    command_id text PRIMARY KEY,
    recipient_id bigint NOT NULL,
    username text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    balance_after bigint NOT NULL CHECK (balance_after >= 0),
    actor text NOT NULL,
    reason text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX test_wallet_credits_recipient_date_idx ON public.test_wallet_credits (recipient_id, created_at DESC);
CREATE INDEX test_wallet_credits_date_idx ON public.test_wallet_credits (created_at DESC);
CREATE INDEX test_wallet_transfers_date_idx ON public.test_wallet_transfers (created_at DESC);

CREATE VIEW public.test_wallet_ledger AS
SELECT 'local:' || sender_id || ':' || request_id AS id, sender_id, recipient_id, amount, created_at,
       NULL::text AS actor, NULL::text AS reason, NULL::text AS username
FROM public.test_wallet_transfers
UNION ALL
SELECT 'credit:' || command_id, NULL::bigint, recipient_id, amount, created_at, actor, reason, username
FROM public.test_wallet_credits;
