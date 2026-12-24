DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.test_wallet_crypto_accounts) OR
       EXISTS (SELECT 1 FROM public.test_wallet_credits WHERE source <> 'admin') THEN
        RAISE EXCEPTION 'Wallet funding records exist. Roll back the binaries without dropping the funding schema.';
    END IF;
END
$$;

WITH updated AS (
    UPDATE public.bots
    SET commands=(SELECT COALESCE(jsonb_agg(item ORDER BY ordinal),'[]'::jsonb)
                  FROM jsonb_array_elements(commands) WITH ORDINALITY AS command(item,ordinal)
                  WHERE item <> '{"command":"buy","description":"add Test GRAM to your wallet"}'::jsonb)
    WHERE bot_user_id=1250000018 AND owner_user_id=1250000018
      AND commands @> '[{"command":"buy","description":"add Test GRAM to your wallet"}]'::jsonb
    RETURNING bot_user_id
)
UPDATE public.users SET bot_info_version=bot_info_version+1 WHERE id IN (SELECT bot_user_id FROM updated);

DROP TABLE public.test_wallet_crypto_accounts;
DROP VIEW public.test_wallet_ledger;
ALTER TABLE public.test_wallet_credits
    DROP CONSTRAINT test_wallet_credits_payment_check, DROP COLUMN source, DROP COLUMN payment_amount;
CREATE VIEW public.test_wallet_ledger AS
SELECT 'local:' || sender_id || ':' || request_id AS id, sender_id, recipient_id, amount, created_at,
       NULL::text AS actor, NULL::text AS reason, NULL::text AS username
FROM public.test_wallet_transfers
UNION ALL
SELECT 'credit:' || command_id, NULL::bigint, recipient_id, amount, created_at, actor, reason, username
FROM public.test_wallet_credits;
