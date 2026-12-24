CREATE TABLE public.star_gift_admin_regular_grants (
    recipient_peer_type text NOT NULL CHECK (recipient_peer_type IN ('user', 'channel')),
    recipient_peer_id bigint NOT NULL,
    command_key text NOT NULL,
    request_fingerprint bytea NOT NULL,
    saved_gift_id bigint NOT NULL UNIQUE REFERENCES public.peer_star_gifts(id),
    PRIMARY KEY (recipient_peer_type, recipient_peer_id, command_key)
);
