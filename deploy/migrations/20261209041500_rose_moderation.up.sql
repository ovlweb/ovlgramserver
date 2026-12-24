INSERT INTO public.users (id, access_hash, phone, first_name, username, is_bot, bot_info_version, about)
VALUES (1250000019, 6710392341857216027, '', 'Rose Moderation', 'rosemodbot', true, 1,
        'Built-in OwpenGram group moderator. Add to a supergroup and grant the moderation permissions you want it to use.')
ON CONFLICT DO NOTHING;

INSERT INTO public.peer_usernames (username_lower,username,peer_type,peer_id,active,editable,sort_order,updated_at)
SELECT 'rosemodbot','rosemodbot','user',id,true,false,0,now()
FROM public.users WHERE id=1250000019 AND username='rosemodbot' AND is_bot
ON CONFLICT DO NOTHING;

INSERT INTO public.bots (bot_user_id,owner_user_id,token_secret,description,bot_nochats,commands)
SELECT peer_id,peer_id,replace(gen_random_uuid()::text,'-',''),
       'Supergroup warnings, bans, mutes and message removal. Use /help in the group.',false,
       '[{"command":"help","description":"list moderation commands"},{"command":"warn","description":"warn the member in the replied message"},{"command":"warnings","description":"view the member warning count"},{"command":"resetwarns","description":"clear the member warnings"},{"command":"ban","description":"ban the member in the replied message"},{"command":"unban","description":"unban a user by ID or reply"},{"command":"mute","description":"mute the member in the replied message"},{"command":"unmute","description":"remove a mute"},{"command":"del","description":"delete the replied message"}]'::jsonb
FROM public.peer_usernames WHERE username_lower='rosemodbot' AND peer_id=1250000019
ON CONFLICT DO NOTHING;

CREATE TABLE public.rose_warnings (
    channel_id bigint NOT NULL REFERENCES public.channels(id) ON DELETE CASCADE,
    command_message_id integer NOT NULL,
    target_user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    actor_user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    reason text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_id,command_message_id)
);
CREATE INDEX rose_warnings_target_idx ON public.rose_warnings (channel_id,target_user_id);

-- Existing installations already seeded the reference verifier before Rose
-- existed. Add a sample mark only from that original bundled configuration.
INSERT INTO public.custom_verifications
    (verifier_bot_id,peer_type,peer_id,icon_document_id,description,created_at,updated_at)
SELECT v.bot_id,'user',1250000019,v.icon_document_id,
       'Sample third-party mark from the bundled OwpenGram verifier.',now(),now()
FROM public.bot_verifier_settings v
JOIN public.users u ON u.id=1250000019 AND u.username='rosemodbot' AND u.is_bot
WHERE v.bot_id=1250000013 AND v.enabled AND v.granted_by='startup-seed'
AND v.icon_document_id=5237699328843200968
ON CONFLICT DO NOTHING;
