CREATE TABLE public.hosted_bots (
 bot_id bigint PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
 owner_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
 program jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.test_wallet_numbers ADD COLUMN active_login boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX wallet_active_number ON public.test_wallet_numbers(owner_id) WHERE active_login;
CREATE TABLE public.premium_number_orders(
 charge_id text PRIMARY KEY,
 buyer_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
 number text NOT NULL UNIQUE REFERENCES public.test_wallet_numbers(number)
);
