CREATE OR REPLACE VIEW public.test_wallet_ledger AS
SELECT 'local:' || sender_id || ':' || request_id AS id, sender_id, recipient_id, amount, created_at,
       NULL::text AS actor, NULL::text AS reason, NULL::text AS username, 'transfer'::text AS source
FROM public.test_wallet_transfers
UNION ALL
SELECT 'credit:' || command_id, NULL::bigint, recipient_id, amount, created_at, actor, reason, username, source
FROM public.test_wallet_credits;
DROP TABLE wallet_deals,gram_star_quotes;
ALTER TABLE test_wallets DROP COLUMN key_backup;
