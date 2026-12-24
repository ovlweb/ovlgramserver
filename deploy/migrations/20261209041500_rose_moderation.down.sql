DROP TABLE public.rose_warnings;
-- A running server can already have messages and memberships for the bot.
-- Keep its account identity on rollback so that history retains its sender.
DELETE FROM public.custom_verifications
WHERE verifier_bot_id=1250000013 AND peer_type='user' AND peer_id=1250000019
AND granted_by_user_id=0 AND description='Sample third-party mark from the bundled OwpenGram verifier.';
