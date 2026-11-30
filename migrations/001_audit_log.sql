-- Apply with a migration administrator, never the web application's credentials.
-- These group roles do not contain passwords. Provision separate LOGIN roles and
-- grant auditproof_app or auditproof_reader to them outside this migration.
BEGIN;

DO $roles$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auditproof_owner') THEN
        CREATE ROLE auditproof_owner NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auditproof_app') THEN
        CREATE ROLE auditproof_app NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auditproof_reader') THEN
        CREATE ROLE auditproof_reader NOLOGIN;
    END IF;
END
$roles$;

CREATE SCHEMA IF NOT EXISTS auditproof AUTHORIZATION auditproof_owner;
REVOKE ALL ON SCHEMA auditproof FROM PUBLIC;

CREATE TABLE IF NOT EXISTS auditproof.events (
    tenant_id text NOT NULL CHECK (length(tenant_id) BETWEEN 1 AND 128),
    sequence bigint NOT NULL CHECK (sequence > 0),
    event_id text NOT NULL CHECK (length(event_id) BETWEEN 1 AND 128),
    actor text NOT NULL CHECK (length(actor) BETWEEN 1 AND 512),
    action text NOT NULL CHECK (length(action) BETWEEN 1 AND 256),
    resource text NOT NULL CHECK (length(resource) BETWEEN 1 AND 1024),
    occurred_at timestamptz(6) NOT NULL,
    -- Store canonical bytes as text. jsonb reserialization must not change the
    -- byte representation committed into the event hash.
    data text NOT NULL CHECK (octet_length(data) <= 65536 AND jsonb_typeof(data::jsonb) = 'object'),
    hash_chain text NOT NULL CHECK (hash_chain ~ '^v2:[A-Za-z0-9_-]{43}$'),
    PRIMARY KEY (tenant_id, sequence),
    UNIQUE (tenant_id, event_id)
);
ALTER TABLE auditproof.events OWNER TO auditproof_owner;
REVOKE ALL ON auditproof.events FROM PUBLIC, auditproof_app, auditproof_reader;
GRANT USAGE ON SCHEMA auditproof TO auditproof_app, auditproof_reader;
GRANT SELECT, INSERT ON auditproof.events TO auditproof_app;
GRANT SELECT ON auditproof.events TO auditproof_reader;

CREATE OR REPLACE FUNCTION auditproof.reject_event_mutation()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $immutable$
BEGIN
    RAISE EXCEPTION 'auditproof events are append-only' USING ERRCODE = '42501';
END;
$immutable$;
ALTER FUNCTION auditproof.reject_event_mutation() OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.reject_event_mutation() FROM PUBLIC;
DROP TRIGGER IF EXISTS auditproof_immutable_rows ON auditproof.events;
CREATE TRIGGER auditproof_immutable_rows
    BEFORE UPDATE OR DELETE ON auditproof.events
    FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation();
DROP TRIGGER IF EXISTS auditproof_immutable_table ON auditproof.events;
CREATE TRIGGER auditproof_immutable_table
    BEFORE TRUNCATE ON auditproof.events
    FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation();
ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows;
ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_table;

-- This is a service database role, not one PostgreSQL role per end-customer.
-- Tenant authorization belongs to the HTTP principal and every Store query is
-- explicitly tenant-filtered. Do not distribute service database credentials.
-- A PostgreSQL administrator can disable guards or destroy data. Independent
-- signed checkpoints and protected backups are required for that threat model.
COMMIT;
