DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.group_calls WHERE kind = 'live_story') THEN
        RAISE EXCEPTION 'Keep the live story call records when rolling back binaries';
    END IF;
END
$$;

DROP INDEX public.group_calls_active_live_story_owner_uniq;
ALTER TABLE public.group_calls
    DROP CONSTRAINT group_calls_kind_check,
    DROP CONSTRAINT group_calls_story_check,
    DROP COLUMN story_owner_type,
    DROP COLUMN story_owner_id,
    DROP COLUMN story_id,
    ADD CONSTRAINT group_calls_kind_check CHECK (kind IN ('channel', 'conference'));
