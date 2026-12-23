-- Tables and functions of tetra-auth. Run it as a migration, for example with psql -f.
-- Every id_hash and secret_hash is the SHA-256 of a random 256-bit secret in base64url.
-- Times are Unix seconds and come from the caller.

CREATE SCHEMA IF NOT EXISTS auth;

CREATE TABLE IF NOT EXISTS auth.sessions (
    id_hash text COLLATE "C" PRIMARY KEY CHECK (length(id_hash) = 43),
    subject text NOT NULL,
    tenant text NOT NULL,
    created bigint NOT NULL,
    seen bigint NOT NULL,
    expires bigint NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_owner ON auth.sessions (tenant, subject);
CREATE INDEX IF NOT EXISTS sessions_expires ON auth.sessions (expires);

CREATE TABLE IF NOT EXISTS auth.api_keys (
    id text COLLATE "C" PRIMARY KEY CHECK (length(id) = 24),
    secret_hash text COLLATE "C" NOT NULL CHECK (length(secret_hash) = 43),
    owner text NOT NULL,
    tenant text NOT NULL,
    scopes text NOT NULL,
    created bigint NOT NULL,
    expires bigint NOT NULL,
    revoked boolean NOT NULL DEFAULT false,
    replaces text
);
CREATE INDEX IF NOT EXISTS api_keys_owner ON auth.api_keys (tenant, owner);

CREATE OR REPLACE FUNCTION auth.session_live(s auth.sessions, moment bigint, idle bigint)
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT s.expires > moment AND s.seen + idle > moment
$$;

CREATE OR REPLACE FUNCTION auth.session_create(
    hash text, who text, place text, moment bigint, until bigint
) RETURNS bigint LANGUAGE sql AS $$
    INSERT INTO auth.sessions VALUES (hash, who, place, moment, moment, until) RETURNING 1::bigint
$$;

CREATE OR REPLACE FUNCTION auth.session_find(hash text, moment bigint, idle bigint)
RETURNS TABLE (subject text, tenant text, created bigint, seen bigint, expires bigint)
LANGUAGE sql STABLE AS $$
    SELECT s.subject, s.tenant, s.created, s.seen, s.expires
    FROM auth.sessions s
    WHERE s.id_hash = hash AND auth.session_live(s, moment, idle)
$$;

CREATE OR REPLACE FUNCTION auth.session_touch(hash text, moment bigint, idle bigint)
RETURNS bigint LANGUAGE sql AS $$
    WITH kept AS (
        UPDATE auth.sessions s SET seen = greatest(s.seen, moment)
        WHERE s.id_hash = hash AND auth.session_live(s, moment, idle)
        RETURNING 1
    ) SELECT count(*) FROM kept
$$;

CREATE OR REPLACE FUNCTION auth.session_rotate(
    hash text, moment bigint, idle bigint, next_hash text
) RETURNS bigint LANGUAGE sql AS $$
    WITH kept AS (
        UPDATE auth.sessions s SET id_hash = next_hash, seen = greatest(s.seen, moment)
        WHERE s.id_hash = hash AND auth.session_live(s, moment, idle)
        RETURNING 1
    ) SELECT count(*) FROM kept
$$;

CREATE OR REPLACE FUNCTION auth.session_revoke(hash text)
RETURNS bigint LANGUAGE sql AS $$
    WITH gone AS (DELETE FROM auth.sessions s WHERE s.id_hash = hash RETURNING 1)
    SELECT count(*) FROM gone
$$;

CREATE OR REPLACE FUNCTION auth.session_revoke_all(place text, who text)
RETURNS bigint LANGUAGE sql AS $$
    WITH gone AS (
        DELETE FROM auth.sessions s WHERE s.tenant = place AND s.subject = who RETURNING 1
    ) SELECT count(*) FROM gone
$$;

-- Delete a bounded number of dead rows.
CREATE OR REPLACE FUNCTION auth.session_sweep(moment bigint, idle bigint)
RETURNS bigint LANGUAGE sql AS $$
    WITH gone AS (
        DELETE FROM auth.sessions WHERE id_hash IN (
            SELECT s.id_hash FROM auth.sessions s
            WHERE NOT auth.session_live(s, moment, idle)
            LIMIT 1000 FOR UPDATE SKIP LOCKED
        ) RETURNING 1
    ) SELECT count(*) FROM gone
$$;

CREATE OR REPLACE FUNCTION auth.key_create(
    key_id text, hash text, who text, place text, allowed text, moment bigint, until bigint
) RETURNS bigint LANGUAGE sql AS $$
    INSERT INTO auth.api_keys (id, secret_hash, owner, tenant, scopes, created, expires)
    VALUES (key_id, hash, who, place, allowed, moment, until) RETURNING 1::bigint
$$;

CREATE OR REPLACE FUNCTION auth.key_find(key_id text, moment bigint)
RETURNS TABLE (secret_hash text, owner text, tenant text, scopes text, expires bigint)
LANGUAGE sql STABLE AS $$
    SELECT k.secret_hash, k.owner, k.tenant, k.scopes, k.expires
    FROM auth.api_keys k
    WHERE k.id = key_id AND NOT k.revoked AND k.expires > moment
$$;

-- Issue a successor with the same rights. The old key ends after the overlap at the latest,
-- and a key has at most one successor.
CREATE OR REPLACE FUNCTION auth.key_rotate(
    place text, old_id text, new_id text, hash text, moment bigint, until bigint, overlap bigint
) RETURNS bigint LANGUAGE sql AS $$
    WITH old AS (
        UPDATE auth.api_keys k SET expires = least(k.expires, moment + overlap)
        WHERE k.id = old_id AND k.tenant = place AND NOT k.revoked AND k.expires > moment
            AND NOT EXISTS (SELECT FROM auth.api_keys n WHERE n.replaces = old_id)
        RETURNING k.owner, k.tenant, k.scopes
    ), made AS (
        INSERT INTO auth.api_keys
        SELECT new_id, hash, old.owner, old.tenant, old.scopes, moment, until, false, old_id
        FROM old RETURNING 1
    ) SELECT count(*) FROM made
$$;
CREATE UNIQUE INDEX IF NOT EXISTS api_keys_replaces ON auth.api_keys (replaces);

CREATE OR REPLACE FUNCTION auth.key_revoke(place text, key_id text)
RETURNS bigint LANGUAGE sql AS $$
    WITH gone AS (
        UPDATE auth.api_keys k SET revoked = true
        WHERE k.id = key_id AND k.tenant = place AND NOT k.revoked
        RETURNING 1
    ) SELECT count(*) FROM gone
$$;

-- Logins that came back from an identity provider. A state works once. Rows are written only
-- for states this service signed, so requests that never log in cost no storage.
CREATE TABLE IF NOT EXISTS auth.used_logins (
    state_hash text COLLATE "C" PRIMARY KEY CHECK (length(state_hash) = 43),
    expires bigint NOT NULL
);
CREATE INDEX IF NOT EXISTS used_logins_expires ON auth.used_logins (expires);

-- Mark a state as used. Return 0 if it was used before.
CREATE OR REPLACE FUNCTION auth.login_use(hash text, until bigint)
RETURNS bigint LANGUAGE sql AS $$
    WITH made AS (
        INSERT INTO auth.used_logins VALUES (hash, until) ON CONFLICT DO NOTHING RETURNING 1
    ) SELECT count(*) FROM made
$$;

CREATE OR REPLACE FUNCTION auth.login_sweep(moment bigint)
RETURNS bigint LANGUAGE sql AS $$
    WITH gone AS (
        DELETE FROM auth.used_logins WHERE state_hash IN (
            SELECT l.state_hash FROM auth.used_logins l WHERE l.expires <= moment
            LIMIT 1000 FOR UPDATE SKIP LOCKED
        ) RETURNING 1
    ) SELECT count(*) FROM gone
$$;
