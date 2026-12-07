-- Transaction body: Apply owns the transaction and records the original checksum.
-- A populated legacy history requires a separately reviewed verified backfill.
DO $empty_history$
BEGIN
    IF EXISTS (SELECT 1 FROM auditproof.events) THEN
        RAISE EXCEPTION 'populated history requires a separately reviewed migration/backfill path; do not delete history to proceed' USING ERRCODE = '55000';
    END IF;
END
$empty_history$;

CREATE TABLE auditproof.publication_tasks (
    tenant_id text NOT NULL,
    event_sequence bigint NOT NULL CHECK (event_sequence > 0),
    task_kind text NOT NULL CHECK (task_kind = 'head_receipt'),
    event_hash text NOT NULL CHECK (event_hash ~ '^v2:[A-Za-z0-9_-]{43}$'),
    predecessor_sequence bigint NOT NULL CHECK (predecessor_sequence = event_sequence - 1),
    PRIMARY KEY (tenant_id, event_sequence, task_kind),
    FOREIGN KEY (tenant_id, event_sequence) REFERENCES auditproof.events (tenant_id, sequence)
);
ALTER TABLE auditproof.publication_tasks OWNER TO auditproof_owner;

CREATE TABLE auditproof.publication_work (
    tenant_id text NOT NULL,
    event_sequence bigint NOT NULL,
    task_kind text NOT NULL,
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'leased', 'completed')),
    PRIMARY KEY (tenant_id, event_sequence, task_kind),
    FOREIGN KEY (tenant_id, event_sequence, task_kind)
        REFERENCES auditproof.publication_tasks (tenant_id, event_sequence, task_kind)
);
ALTER TABLE auditproof.publication_work OWNER TO auditproof_owner;

CREATE TABLE auditproof.publication_admission (
    id smallint PRIMARY KEY CHECK (id = 1),
    pending_count bigint NOT NULL CHECK (pending_count >= 0),
    capacity bigint NOT NULL DEFAULT 1000 CHECK (capacity > 0)
);
ALTER TABLE auditproof.publication_admission OWNER TO auditproof_owner;
INSERT INTO auditproof.publication_admission (id, pending_count, capacity) VALUES (1, 0, 1000);

REVOKE ALL ON auditproof.publication_tasks, auditproof.publication_work,
    auditproof.publication_admission FROM PUBLIC, auditproof_app, auditproof_reader;
GRANT SELECT ON auditproof.publication_tasks, auditproof.publication_work,
    auditproof.publication_admission TO auditproof_app, auditproof_reader;

CREATE TRIGGER auditproof_immutable_rows BEFORE UPDATE OR DELETE ON auditproof.publication_tasks
    FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation();
CREATE TRIGGER auditproof_immutable_table BEFORE TRUNCATE ON auditproof.publication_tasks
    FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation();
ALTER TABLE auditproof.publication_tasks ENABLE ALWAYS TRIGGER auditproof_immutable_rows;
ALTER TABLE auditproof.publication_tasks ENABLE ALWAYS TRIGGER auditproof_immutable_table;

-- Matches Go AdvisoryLockKey("auditproof.events", tenant): length-prefixed UTF-8,
-- SHA-256, first eight bytes in big-endian order, with the high bit masked off.
CREATE FUNCTION auditproof.tenant_lock_key(p_tenant text) RETURNS bigint
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
AS $lock_key$
    WITH digest AS (
        SELECT sha256(
            int4send(octet_length(convert_to('auditproof.events', 'UTF8'))) ||
            convert_to('auditproof.events', 'UTF8') ||
            int4send(octet_length(convert_to(p_tenant, 'UTF8'))) ||
            convert_to(p_tenant, 'UTF8')
        ) AS bytes
    )
    SELECT ((get_byte(bytes, 0)::bigint & 127) << 56)
         | (get_byte(bytes, 1)::bigint << 48)
         | (get_byte(bytes, 2)::bigint << 40)
         | (get_byte(bytes, 3)::bigint << 32)
         | (get_byte(bytes, 4)::bigint << 24)
         | (get_byte(bytes, 5)::bigint << 16)
         | (get_byte(bytes, 6)::bigint << 8)
         | get_byte(bytes, 7)::bigint
    FROM digest
$lock_key$;
ALTER FUNCTION auditproof.tenant_lock_key(text) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.tenant_lock_key(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auditproof.tenant_lock_key(text) TO auditproof_app, auditproof_reader;

CREATE FUNCTION auditproof.append_event_v1(
    p_tenant text, p_sequence bigint, p_event_id text, p_actor text,
    p_action text, p_resource text, p_occurred_at timestamptz, p_data text,
    p_event_hash text, p_expected_previous_hash text
) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $append_event$
DECLARE
    v_sequence bigint;
    v_hash text;
    v_pending bigint;
    v_capacity bigint;
BEGIN
    -- STRICT would silently return without doing work on NULL input.
    IF p_tenant IS NULL OR p_sequence IS NULL OR p_event_id IS NULL OR p_actor IS NULL
       OR p_action IS NULL OR p_resource IS NULL OR p_occurred_at IS NULL
       OR p_data IS NULL OR p_event_hash IS NULL OR p_expected_previous_hash IS NULL THEN
        RAISE EXCEPTION 'append fields must be nonnull' USING ERRCODE = '22023';
    END IF;
    IF octet_length(p_tenant) NOT BETWEEN 1 AND 128
       OR octet_length(p_event_id) NOT BETWEEN 1 AND 128
       OR octet_length(p_actor) NOT BETWEEN 1 AND 512
       OR octet_length(p_action) NOT BETWEEN 1 AND 256
       OR octet_length(p_resource) NOT BETWEEN 1 AND 1024
       OR btrim(p_tenant) = '' OR btrim(p_event_id) = '' OR btrim(p_actor) = ''
       OR btrim(p_action) = '' OR btrim(p_resource) = ''
       OR p_tenant ~ '[\x01-\x1f\x7f]' OR p_event_id ~ '[\x01-\x1f\x7f]'
       OR p_actor ~ '[\x01-\x1f\x7f]' OR p_action ~ '[\x01-\x1f\x7f]'
       OR p_resource ~ '[\x01-\x1f\x7f]'
       OR p_sequence <= 0 OR NOT isfinite(p_occurred_at)
       OR octet_length(p_data) > 65536 OR jsonb_typeof(p_data::jsonb) IS DISTINCT FROM 'object'
       OR p_event_hash !~ '^v2:[A-Za-z0-9_-]{43}$' THEN
        RAISE EXCEPTION 'invalid append fields' USING ERRCODE = '22023';
    END IF;

    PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
    SELECT sequence, hash_chain INTO v_sequence, v_hash
        FROM auditproof.events WHERE tenant_id = p_tenant ORDER BY sequence DESC LIMIT 1;
    IF NOT FOUND THEN
        v_sequence := 0;
        v_hash := '';
    END IF;
    IF v_sequence = 9223372036854775807 THEN
        RAISE EXCEPTION 'tenant sequence exhausted' USING ERRCODE = 'AP001';
    END IF;
    IF p_sequence <> v_sequence + 1 OR p_expected_previous_hash <> v_hash THEN
        RAISE EXCEPTION 'tenant predecessor does not match' USING ERRCODE = 'AP001';
    END IF;

    SELECT pending_count, capacity INTO v_pending, v_capacity
        FROM auditproof.publication_admission WHERE id = 1 FOR UPDATE;
    IF NOT FOUND OR v_pending >= v_capacity THEN
        RAISE EXCEPTION 'publication admission unavailable' USING ERRCODE = 'AP002';
    END IF;
    INSERT INTO auditproof.events
        (tenant_id, sequence, event_id, actor, action, resource, occurred_at, data, hash_chain)
        VALUES (p_tenant, p_sequence, p_event_id, p_actor, p_action, p_resource,
                p_occurred_at, p_data, p_event_hash);
    INSERT INTO auditproof.publication_tasks
        (tenant_id, event_sequence, task_kind, event_hash, predecessor_sequence)
        VALUES (p_tenant, p_sequence, 'head_receipt', p_event_hash, p_sequence - 1);
    INSERT INTO auditproof.publication_work (tenant_id, event_sequence, task_kind)
        VALUES (p_tenant, p_sequence, 'head_receipt');
    UPDATE auditproof.publication_admission SET pending_count = pending_count + 1 WHERE id = 1;
END
$append_event$;
ALTER FUNCTION auditproof.append_event_v1(text,bigint,text,text,text,text,timestamptz,text,text,text)
    OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.append_event_v1(text,bigint,text,text,text,text,timestamptz,text,text,text)
    FROM PUBLIC, auditproof_app, auditproof_reader;
GRANT EXECUTE ON FUNCTION auditproof.append_event_v1(text,bigint,text,text,text,text,timestamptz,text,text,text)
    TO auditproof_app;
REVOKE INSERT ON auditproof.events FROM auditproof_app;
