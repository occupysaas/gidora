-- A program can have an account of its own. It is an account like any other, but nobody
-- signs in with it: it has no email address, and only the program's secret gives access.
-- It stays when the program is deleted, because issues and their history name it.
ALTER TABLE users
    ALTER COLUMN email DROP NOT NULL,
    ADD COLUMN program boolean NOT NULL DEFAULT false,
    ADD CHECK (program = (email IS NULL)),
    ADD CHECK (NOT (program AND administrator));

-- While a secret is being replaced, the previous one works until previous_until.
ALTER TABLE oauth_apps
    ADD COLUMN own_account text UNIQUE REFERENCES users,
    ADD COLUMN previous_hash bytea,
    ADD COLUMN previous_until timestamptz;

SELECT audit_table('settings','oauth_apps','id','name','active scopes own_account previous_until','secret_hash redirects description');
