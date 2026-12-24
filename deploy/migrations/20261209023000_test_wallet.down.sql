DELETE FROM public.bots WHERE bot_user_id = 1250000018 AND owner_user_id = 1250000018;
DELETE FROM public.peer_usernames WHERE username_lower = 'fragmentwalletbot' AND peer_id = 1250000018;
UPDATE public.users SET username = '', updated_at = now()
WHERE id = 1250000018 AND username = 'fragmentwalletbot';

DROP TABLE public.test_wallet_numbers;
DROP TABLE public.test_wallet_transfers;
DROP TABLE public.test_wallets;
