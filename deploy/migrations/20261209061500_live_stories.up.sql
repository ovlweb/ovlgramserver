ALTER TABLE public.group_calls
    DROP CONSTRAINT group_calls_kind_check,
    ADD CONSTRAINT group_calls_kind_check CHECK (kind IN ('channel', 'conference', 'live_story')),
    ADD COLUMN story_owner_type text NOT NULL DEFAULT '',
    ADD COLUMN story_owner_id bigint NOT NULL DEFAULT 0,
    ADD COLUMN story_id integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT group_calls_story_check CHECK (
        (kind <> 'live_story' AND story_owner_type = '' AND story_owner_id = 0 AND story_id = 0)
        OR
        (kind = 'live_story' AND channel_id = 0 AND story_owner_type IN ('user', 'channel')
         AND story_owner_id > 0 AND story_id > 0)
    );

CREATE UNIQUE INDEX group_calls_active_live_story_owner_uniq
    ON public.group_calls (story_owner_type, story_owner_id)
    WHERE kind = 'live_story' AND state = 'active';
