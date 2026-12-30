-- Links that people asked for because they forgot their password. They are apart
-- from users.reset_hash, so that a stranger who asks can't end an invitation.
CREATE TABLE password_requests (
    hash       bytea PRIMARY KEY,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX password_requests_account ON password_requests (account_id, created_at);
