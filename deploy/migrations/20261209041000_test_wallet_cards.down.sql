DROP TRIGGER test_wallet_detach_gift ON public.peer_star_gifts;
DROP FUNCTION public.test_wallet_detach_gift();
DROP TABLE public.test_wallet_gifts;
DROP INDEX public.test_wallet_transfers_sender_date_idx;
ALTER TABLE public.test_wallets DROP COLUMN card_gift_id, DROP COLUMN card_theme, DROP COLUMN username_asset_id;
