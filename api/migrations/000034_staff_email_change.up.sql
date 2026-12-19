-- phase: expand
-- For a scoped migrator, the owner grants REFERENCES (id) on public.moderators.
DO $$
BEGIN
    IF NOT has_column_privilege('public.moderators', 'id', 'REFERENCES') THEN
        RAISE insufficient_privilege USING
            MESSAGE = 'migration 000034: missing REFERENCES privilege on public.moderators.id',
            HINT = 'The table owner can grant REFERENCES (id) on public.moderators to om_migrate.';
    END IF;
END $$;

CREATE TABLE public.staff_email_change (
    target_id uuid PRIMARY KEY REFERENCES public.moderators(id) ON DELETE CASCADE,
    actor_id uuid NOT NULL REFERENCES public.moderators(id) ON DELETE CASCADE,
    challenge_id uuid NOT NULL UNIQUE,
    target_version integer NOT NULL,
    actor_version integer NOT NULL,
    new_email citext NOT NULL,
    code_hash bytea NOT NULL CHECK (octet_length(code_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'sending', 'delivered', 'failed')),
    bad_attempts smallint NOT NULL DEFAULT 0 CHECK (bad_attempts BETWEEN 0 AND 5),
    CHECK (target_id <> actor_id AND target_version > 0 AND actor_version > 0)
);
CREATE INDEX staff_email_change_actor_idx ON public.staff_email_change (actor_id);
CREATE INDEX staff_email_change_address_idx ON public.staff_email_change (new_email);

REVOKE ALL ON public.staff_email_change FROM PUBLIC, om_api, om_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.staff_email_change TO om_api;
GRANT SELECT (target_id, actor_id, target_version, actor_version, challenge_id, new_email, code_hash, expires_at, state),
    UPDATE (state) ON public.staff_email_change TO om_worker;