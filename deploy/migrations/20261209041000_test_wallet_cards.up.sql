ALTER TABLE public.test_wallets
    ADD COLUMN username_asset_id bigint REFERENCES public.collectible_usernames(id) ON DELETE SET NULL,
    ADD COLUMN card_theme text NOT NULL DEFAULT 'mint'
        CHECK (card_theme IN ('mint', 'indigo', 'amber')),
    ADD COLUMN card_gift_id bigint REFERENCES public.peer_star_gifts(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX test_wallets_username_asset_idx ON public.test_wallets (username_asset_id)
    WHERE username_asset_id IS NOT NULL;
CREATE INDEX test_wallet_transfers_sender_date_idx ON public.test_wallet_transfers (sender_id, created_at DESC);

CREATE TABLE public.test_wallet_gifts (
    user_id bigint NOT NULL REFERENCES public.test_wallets(user_id) ON DELETE CASCADE,
    saved_gift_id bigint NOT NULL REFERENCES public.peer_star_gifts(id) ON DELETE CASCADE,
    added_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, saved_gift_id)
);

CREATE FUNCTION public.test_wallet_detach_gift() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.owner_peer_type IS DISTINCT FROM OLD.owner_peer_type
        OR NEW.owner_peer_id IS DISTINCT FROM OLD.owner_peer_id
        OR NEW.lifecycle_status <> 'active' THEN
        DELETE FROM public.test_wallet_gifts WHERE saved_gift_id=OLD.id AND user_id=OLD.owner_peer_id;
        UPDATE public.test_wallets SET card_gift_id=NULL WHERE card_gift_id=OLD.id AND user_id=OLD.owner_peer_id;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER test_wallet_detach_gift
AFTER UPDATE OF owner_peer_type,owner_peer_id,lifecycle_status ON public.peer_star_gifts
FOR EACH ROW EXECUTE FUNCTION public.test_wallet_detach_gift();
