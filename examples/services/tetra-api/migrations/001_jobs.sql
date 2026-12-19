-- Apply once to the disposable database. All application calls are bound statements.
BEGIN;
CREATE SCHEMA jobs;

-- A tenant's head serializes allocation of event IDs with commit. Sequence allocation
-- alone could let an earlier, slower writer disappear behind a subscriber's cursor.
CREATE TABLE jobs.stream (
    tenant integer PRIMARY KEY CHECK (tenant > 0),
    head integer NOT NULL DEFAULT 0
);

CREATE TABLE jobs.job (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant integer NOT NULL REFERENCES jobs.stream,
    operation text NOT NULL CHECK (octet_length(operation) BETWEEN 1 AND 64),
    fingerprint bytea NOT NULL CHECK (octet_length(fingerprint) = 32),
    payload jsonb NOT NULL,
    position integer NOT NULL,
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','done','failed','uncertain')),
    UNIQUE (tenant, operation),
    UNIQUE (tenant, position),
    UNIQUE (tenant, id)
);

CREATE TABLE jobs.outbox (
    id uuid PRIMARY KEY,
    tenant integer NOT NULL,
    parent text NOT NULL CHECK (octet_length(parent) = 55),
    attempt integer NOT NULL DEFAULT 0,
    available timestamptz NOT NULL DEFAULT clock_timestamp(),
    finished timestamptz,
    FOREIGN KEY (tenant, id) REFERENCES jobs.job(tenant, id)
);

CREATE INDEX pending ON jobs.outbox (available, id) WHERE finished IS NULL;

CREATE TABLE jobs.change (
    tenant integer NOT NULL,
    sequence integer NOT NULL,
    id uuid NOT NULL,
    state text NOT NULL,
    PRIMARY KEY (tenant, sequence),
    FOREIGN KEY (tenant, id) REFERENCES jobs.job(tenant, id)
);

CREATE FUNCTION jobs.submit(t integer, k text, p jsonb, trace text)
RETURNS TABLE (code integer, id uuid, state text, "position" integer)
LANGUAGE plpgsql AS $$
DECLARE
    digest bytea := sha256(convert_to(p::text, 'UTF8'));
    item jobs.job%ROWTYPE;
    ordinal integer;
BEGIN
    INSERT INTO jobs.stream (tenant) VALUES (t) ON CONFLICT DO NOTHING;
    SELECT s.head INTO ordinal FROM jobs.stream s WHERE s.tenant = t FOR UPDATE;
    SELECT j.* INTO item FROM jobs.job j WHERE j.tenant = t AND j.operation = k;
    IF FOUND THEN
        IF item.fingerprint <> digest THEN
            RETURN QUERY SELECT 409, NULL::uuid, NULL::text, NULL::integer;
        ELSE
            RETURN QUERY SELECT 200, item.id, item.state, item.position;
        END IF;
        RETURN;
    END IF;
    ordinal := ordinal + 1;
    UPDATE jobs.stream SET head = ordinal WHERE tenant = t;
    INSERT INTO jobs.job (tenant, operation, fingerprint, payload, position)
        VALUES (t, k, digest, p, ordinal) RETURNING * INTO item;
    INSERT INTO jobs.outbox (id, tenant, parent) VALUES (item.id, t, trace);
    INSERT INTO jobs.change VALUES (t, ordinal, item.id, item.state);
    RETURN QUERY SELECT 200, item.id, item.state, item.position;
END
$$;

CREATE FUNCTION jobs.read(t integer, target uuid)
RETURNS TABLE (code integer, id uuid, state text, "position" integer)
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN j.id IS NULL THEN 404 ELSE 200 END, j.id, j.state, j.position
      FROM (VALUES (t)) AS s(tenant)
      LEFT JOIN jobs.job j ON j.tenant = s.tenant AND j.id = target
$$;

CREATE FUNCTION jobs.page(t integer, cursor0 integer, n integer)
RETURNS TABLE (body text)
LANGUAGE sql STABLE AS $$
    SELECT coalesce(jsonb_agg(to_jsonb(row0) ORDER BY row0.position), '[]')::text
      FROM (SELECT j.id, j.state, j.position FROM jobs.job j
            WHERE j.tenant = t AND j.position > cursor0
            ORDER BY j.position LIMIT greatest(1, least(n, 8))) row0
$$;

-- Commit the claim before starting the HTTPS request. An expired claim is reconciled
-- against the peer. A stale acknowledgment cannot finish a newer attempt.
CREATE FUNCTION jobs.claim()
RETURNS TABLE (id uuid, attempt integer, parent text, body text)
LANGUAGE sql AS $$
    WITH candidate AS (
        SELECT o.id FROM jobs.outbox o
        WHERE o.finished IS NULL AND o.available <= clock_timestamp()
        ORDER BY o.available, o.id LIMIT 1 FOR UPDATE SKIP LOCKED
    ), taken AS (
        UPDATE jobs.outbox o SET attempt = o.attempt + 1,
               available = clock_timestamp() + interval '2 seconds'
        FROM candidate c WHERE o.id = c.id
        RETURNING o.id, o.attempt, o.parent, o.tenant
    )
    SELECT a.id, a.attempt, a.parent,
           jsonb_build_object('operation', a.id, 'tenant', a.tenant, 'job', j.payload)::text
      FROM taken a JOIN jobs.job j ON j.tenant = a.tenant AND j.id = a.id
$$;

-- 0: applied; 1: retryable; 2: definitive rejection; 3: unknown outcome.
CREATE FUNCTION jobs.finish(target uuid, generation integer, outcome integer)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
    t integer;
    ordinal integer;
    result text;
BEGIN
    SELECT o.tenant INTO t FROM jobs.outbox o
        WHERE o.id = target AND o.attempt = generation AND o.finished IS NULL FOR UPDATE;
    IF NOT FOUND OR generation < 1 OR outcome NOT BETWEEN 0 AND 3 THEN
        RETURN false;
    END IF;
    IF outcome IN (1, 3) AND generation < 4 THEN
        UPDATE jobs.outbox SET available = clock_timestamp() +
            (100 * (1 << (generation - 1))) * interval '1 millisecond' WHERE id = target;
        RETURN true;
    END IF;
    result := CASE outcome WHEN 0 THEN 'done' WHEN 3 THEN 'uncertain' ELSE 'failed' END;
    UPDATE jobs.stream SET head = head + 1 WHERE tenant = t RETURNING head INTO ordinal;
    UPDATE jobs.job SET state = result WHERE tenant = t AND id = target;
    UPDATE jobs.outbox SET finished = clock_timestamp() WHERE id = target;
    INSERT INTO jobs.change VALUES (t, ordinal, target, result);
    RETURN true;
END
$$;

CREATE FUNCTION jobs.events(t integer, cursor0 integer)
RETURNS TABLE (code integer, cursor1 integer, body text)
LANGUAGE sql STABLE AS $$
    WITH tip AS (
        SELECT coalesce((SELECT head FROM jobs.stream WHERE tenant = t), 0) AS last
    ), batch AS (
        SELECT c.sequence, c.id, c.state FROM jobs.change c, tip
        WHERE c.tenant = t AND c.sequence > cursor0 AND cursor0 BETWEEN tip.last - 128 AND tip.last
        ORDER BY c.sequence LIMIT 8
    )
    SELECT CASE WHEN cursor0 BETWEEN tip.last - 128 AND tip.last THEN 200 ELSE 409 END,
           coalesce(max(b.sequence), cursor0),
           coalesce(string_agg('id: ' || b.sequence || E'\nevent: job\ndata: ' ||
                    jsonb_build_object('id', b.id, 'state', b.state)::text ||
                    E'\n\n', '' ORDER BY b.sequence), '')
      FROM tip LEFT JOIN batch b ON true GROUP BY tip.last
$$;
COMMIT;
