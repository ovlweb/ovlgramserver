DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.live_story_comments) THEN
        RAISE EXCEPTION 'Keep Live Story comments and donation receipts when rolling back binaries';
    END IF;
END
$$;

DROP TABLE public.live_story_comments;
ALTER TABLE public.group_calls
    DROP COLUMN story_messages_enabled,
    DROP COLUMN story_message_min_stars;
