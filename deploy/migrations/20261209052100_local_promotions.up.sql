CREATE TABLE public.promo_dismissals (
    user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    campaign text NOT NULL CHECK (char_length(campaign)=64),
    PRIMARY KEY (user_id,campaign)
);
