DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.star_gift_admin_regular_grants) THEN
        RAISE EXCEPTION 'Keep the administrative gift receipts when rolling back binaries';
    END IF;
END
$$;
DROP TABLE public.star_gift_admin_regular_grants;
