CREATE TABLE wallet_deals(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,user_id bigint NOT NULL REFERENCES test_wallets(user_id) ON DELETE CASCADE,amount bigint NOT NULL CHECK(amount<>0),source text NOT NULL,reason text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE gram_star_quotes(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,stars bigint NOT NULL CHECK(stars>0),expires timestamptz NOT NULL DEFAULT now()+interval '5 minutes');
CREATE INDEX wallet_deal_owner ON wallet_deals(user_id,created_at DESC);
CREATE OR REPLACE VIEW public.test_wallet_ledger AS
SELECT 'local:' || sender_id || ':' || request_id AS id, sender_id, recipient_id, amount, created_at,
       NULL::text AS actor, NULL::text AS reason, NULL::text AS username, 'transfer'::text AS source
FROM public.test_wallet_transfers
UNION ALL
SELECT 'credit:' || command_id, NULL::bigint, recipient_id, amount, created_at, actor, reason, username, source
FROM public.test_wallet_credits
UNION ALL
SELECT 'local:deal:'||id,CASE WHEN amount<0 THEN user_id END,CASE WHEN amount>0 THEN user_id END,abs(amount),created_at,NULL::text,reason,NULL::text,source FROM wallet_deals;
ALTER TABLE test_wallets ADD COLUMN key_backup bytea CHECK(key_backup IS NULL OR octet_length(key_backup)=93);
