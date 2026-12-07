-- The external accepted-state pointer remains authority. These rows coordinate
-- recovery and accounting; they never authenticate retained signatures/custody.
DO $publisher_role$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='auditproof_publisher') THEN CREATE ROLE auditproof_publisher NOLOGIN; END IF;
END $publisher_role$;

CREATE TABLE auditproof.publication_tenants (
 tenant_id text PRIMARY KEY CHECK(octet_length(tenant_id) BETWEEN 1 AND 128 AND btrim(tenant_id)<>'' AND tenant_id !~ '[\x01-\x1f\x7f]'),
 completed_sequence bigint NOT NULL DEFAULT 0 CHECK(completed_sequence>=0),
 checkpoint_sequence bigint NOT NULL DEFAULT 0 CHECK(checkpoint_sequence>=0),
 state_sha256 text NOT NULL DEFAULT '' CHECK(state_sha256='' OR state_sha256~'^[0-9a-f]{64}$'),
 fence bigint NOT NULL DEFAULT 0 CHECK(fence>=0),
 active boolean NOT NULL DEFAULT false,
 lease_sequence bigint NOT NULL DEFAULT 0 CHECK(lease_sequence>=0),
 lease_event_hash text NOT NULL DEFAULT '',
 lease_owner text NOT NULL DEFAULT '' CHECK(lease_owner='' OR lease_owner~'^[0-9a-f]{64}$'),
 expires_at timestamptz NOT NULL DEFAULT '-infinity',
 CHECK((lease_sequence=0 AND lease_event_hash='') OR (lease_sequence>0 AND lease_event_hash~'^v2:[A-Za-z0-9_-]{43}$')),
 CHECK((checkpoint_sequence=0 AND state_sha256='') OR (checkpoint_sequence>0 AND state_sha256<>'')),
 CHECK(NOT active OR (fence>0 AND lease_owner<>'' AND isfinite(expires_at)))
);
CREATE TABLE auditproof.publication_completions (
 tenant_id text NOT NULL REFERENCES auditproof.publication_tenants(tenant_id), fence bigint NOT NULL CHECK(fence>0),
 event_sequence bigint NOT NULL CHECK(event_sequence>=0), event_hash text NOT NULL,
 lease_owner text NOT NULL CHECK(lease_owner~'^[0-9a-f]{64}$'),
 previous_state_sha256 text NOT NULL CHECK(previous_state_sha256~'^[0-9a-f]{64}$'),
 state_sha256 text NOT NULL CHECK(state_sha256~'^[0-9a-f]{64}$' AND state_sha256<>previous_state_sha256),
 receipt_sequence bigint NOT NULL CHECK(receipt_sequence>=0), checkpoint_sequence bigint NOT NULL CHECK(checkpoint_sequence>0),
 idle_recovery boolean NOT NULL DEFAULT false,
 references_json text NOT NULL CHECK(octet_length(references_json) BETWEEN 2 AND 65536 AND jsonb_typeof(references_json::jsonb)='object' AND references_json IS JSON OBJECT WITH UNIQUE KEYS),
 PRIMARY KEY(tenant_id,fence), UNIQUE(tenant_id,checkpoint_sequence),
 CHECK((event_sequence=0 AND event_hash='' AND NOT idle_recovery) OR (event_sequence>0 AND event_hash~'^v2:[A-Za-z0-9_-]{43}$' AND ((NOT idle_recovery AND receipt_sequence=event_sequence) OR (idle_recovery AND receipt_sequence=event_sequence-1))))
);
ALTER TABLE auditproof.publication_tenants OWNER TO auditproof_owner;
ALTER TABLE auditproof.publication_completions OWNER TO auditproof_owner;
REVOKE ALL ON auditproof.publication_tenants,auditproof.publication_completions FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT SELECT ON auditproof.publication_tenants,auditproof.publication_completions TO auditproof_app,auditproof_reader,auditproof_publisher;
GRANT USAGE ON SCHEMA auditproof TO auditproof_publisher;
GRANT SELECT ON auditproof.events,auditproof.publication_tasks,auditproof.publication_work,auditproof.publication_admission,auditproof.schema_migrations TO auditproof_publisher;
CREATE TRIGGER auditproof_immutable_rows BEFORE UPDATE OR DELETE ON auditproof.publication_completions FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation();
CREATE TRIGGER auditproof_immutable_table BEFORE TRUNCATE ON auditproof.publication_completions FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation();
ALTER TABLE auditproof.publication_completions ENABLE ALWAYS TRIGGER auditproof_immutable_rows;
ALTER TABLE auditproof.publication_completions ENABLE ALWAYS TRIGGER auditproof_immutable_table;

CREATE FUNCTION auditproof.claim_publication_v1(p_tenant text,p_owner text,p_ttl_us bigint)
RETURNS TABLE(event_sequence bigint,event_hash text,lease_owner text,lease_fence bigint,expires_at timestamptz,completed_sequence bigint,state_sha256 text,checkpoint_sequence bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $claim$
DECLARE t auditproof.publication_tenants%ROWTYPE; seq bigint; hash text; task_hash text; predecessor bigint; work_state text;
BEGIN
 IF p_tenant IS NULL OR octet_length(p_tenant) NOT BETWEEN 1 AND 128 OR btrim(p_tenant)='' OR p_tenant~'[\x01-\x1f\x7f]' OR p_owner IS NULL OR p_owner!~'^[0-9a-f]{64}$' OR p_ttl_us IS NULL OR p_ttl_us NOT BETWEEN 30000000 AND 900000000 THEN RAISE EXCEPTION 'invalid publication lease input' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 INSERT INTO auditproof.publication_tenants(tenant_id) VALUES(p_tenant) ON CONFLICT DO NOTHING;
 SELECT * INTO t FROM auditproof.publication_tenants WHERE tenant_id=p_tenant FOR UPDATE;
 IF t.active AND t.expires_at>clock_timestamp() THEN RAISE EXCEPTION 'tenant publication lease busy' USING ERRCODE='AP005'; END IF;
 IF t.fence=9223372036854775807 OR t.completed_sequence=9223372036854775807 THEN RAISE EXCEPTION 'publication sequence exhausted' USING ERRCODE='AP001'; END IF;
 SELECT e.sequence,e.hash_chain,q.event_hash,q.predecessor_sequence,w.state INTO seq,hash,task_hash,predecessor,work_state
 FROM auditproof.events e JOIN auditproof.publication_tasks q ON q.tenant_id=e.tenant_id AND q.event_sequence=e.sequence AND q.task_kind='head_receipt'
 JOIN auditproof.publication_work w ON w.tenant_id=q.tenant_id AND w.event_sequence=q.event_sequence AND w.task_kind=q.task_kind
 WHERE e.tenant_id=p_tenant AND e.sequence=t.completed_sequence+1 FOR UPDATE OF w;
 IF FOUND THEN
  IF hash IS DISTINCT FROM task_hash OR predecessor IS DISTINCT FROM t.completed_sequence OR work_state NOT IN ('pending','leased') THEN RAISE EXCEPTION 'publication task differs from event/prefix' USING ERRCODE='AP001'; END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM auditproof.events WHERE tenant_id=p_tenant AND sequence>t.completed_sequence) OR EXISTS(SELECT 1 FROM auditproof.publication_work WHERE tenant_id=p_tenant AND state<>'completed') THEN RAISE EXCEPTION 'publication task/prefix is missing' USING ERRCODE='AP001'; END IF;
  seq:=0;hash:='';
 END IF;
 IF EXISTS(SELECT 1 FROM auditproof.publication_work w WHERE w.tenant_id=p_tenant AND w.event_sequence<=t.completed_sequence AND state<>'completed') THEN RAISE EXCEPTION 'publication completed prefix is inconsistent' USING ERRCODE='AP001'; END IF;
 UPDATE auditproof.publication_tenants SET active=true,lease_sequence=seq,lease_event_hash=hash,lease_owner=p_owner,fence=t.fence+1,expires_at=clock_timestamp()+p_ttl_us*interval '1 microsecond' WHERE tenant_id=p_tenant;
 IF seq>0 THEN UPDATE auditproof.publication_work SET state='leased' WHERE tenant_id=p_tenant AND publication_work.event_sequence=seq AND task_kind='head_receipt'; END IF;
 RETURN QUERY SELECT q.lease_sequence,q.lease_event_hash,q.lease_owner,q.fence,q.expires_at,q.completed_sequence,q.state_sha256,q.checkpoint_sequence FROM auditproof.publication_tenants q WHERE q.tenant_id=p_tenant;
END $claim$;

CREATE FUNCTION auditproof.renew_publication_v1(p_tenant text,p_sequence bigint,p_hash text,p_owner text,p_fence bigint,p_ttl_us bigint)
RETURNS TABLE(expires_at timestamptz,completed_sequence bigint,state_sha256 text,checkpoint_sequence bigint) LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $renew$
DECLARE t auditproof.publication_tenants%ROWTYPE; expiration timestamptz;
BEGIN
 IF p_tenant IS NULL OR octet_length(p_tenant) NOT BETWEEN 1 AND 128 OR btrim(p_tenant)='' OR p_tenant~'[\x01-\x1f\x7f]' OR p_sequence IS NULL OR p_sequence<0 OR p_hash IS NULL OR (p_sequence=0 AND p_hash<>'') OR (p_sequence>0 AND p_hash!~'^v2:[A-Za-z0-9_-]{43}$') OR p_owner IS NULL OR p_owner!~'^[0-9a-f]{64}$' OR p_fence IS NULL OR p_fence<=0 OR p_ttl_us IS NULL OR p_ttl_us NOT BETWEEN 30000000 AND 900000000 THEN RAISE EXCEPTION 'invalid publication renewal' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 SELECT * INTO t FROM auditproof.publication_tenants WHERE tenant_id=p_tenant FOR UPDATE;
 IF NOT FOUND OR NOT t.active OR t.expires_at<=clock_timestamp() OR t.fence<>p_fence OR t.lease_sequence<>p_sequence OR t.lease_event_hash<>p_hash OR t.lease_owner<>p_owner THEN RAISE EXCEPTION 'publication lease lost' USING ERRCODE='AP006'; END IF;
 expiration:=clock_timestamp()+p_ttl_us*interval '1 microsecond';
 UPDATE auditproof.publication_tenants SET expires_at=expiration WHERE tenant_id=p_tenant;
 RETURN QUERY SELECT expiration,t.completed_sequence,t.state_sha256,t.checkpoint_sequence;
END $renew$;

-- Full validation/locks precede the caller's LOCAL protected-pointer CAS. No
-- cloud calls belong between this check and record_publication_v1.
CREATE FUNCTION auditproof.check_publication_completion_v1(p_tenant text,p_sequence bigint,p_hash text,p_owner text,p_fence bigint,p_previous text,p_state text,p_receipt bigint,p_checkpoint bigint,p_refs text,p_idle_recovery boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $check$
DECLARE t auditproof.publication_tenants%ROWTYPE; c auditproof.publication_completions%ROWTYPE; event_hash text; task_hash text; predecessor bigint; work_state text; pending bigint;
BEGIN
 IF p_tenant IS NULL OR octet_length(p_tenant) NOT BETWEEN 1 AND 128 OR btrim(p_tenant)='' OR p_tenant~'[\x01-\x1f\x7f]' OR p_sequence IS NULL OR p_sequence<0 OR p_hash IS NULL OR p_owner IS NULL OR p_owner!~'^[0-9a-f]{64}$' OR p_fence IS NULL OR p_fence<=0 OR p_previous IS NULL OR p_previous!~'^[0-9a-f]{64}$' OR p_state IS NULL OR p_state!~'^[0-9a-f]{64}$' OR p_state=p_previous OR p_receipt IS NULL OR p_receipt<0 OR p_checkpoint IS NULL OR p_checkpoint<=0 OR p_refs IS NULL OR octet_length(p_refs) NOT BETWEEN 2 AND 65536 OR p_idle_recovery IS NULL OR (p_idle_recovery AND p_sequence=0) THEN RAISE EXCEPTION 'invalid publication completion' USING ERRCODE='AP004'; END IF;
 IF (p_sequence=0 AND p_hash<>'') OR (p_sequence>0 AND p_hash!~'^v2:[A-Za-z0-9_-]{43}$') OR jsonb_typeof(p_refs::jsonb) IS DISTINCT FROM 'object' OR NOT(p_refs IS JSON OBJECT WITH UNIQUE KEYS) THEN RAISE EXCEPTION 'invalid publication completion shape' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 SELECT * INTO t FROM auditproof.publication_tenants WHERE tenant_id=p_tenant FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'publication lease lost' USING ERRCODE='AP006'; END IF;
 SELECT * INTO c FROM auditproof.publication_completions WHERE tenant_id=p_tenant AND fence=p_fence;
 IF FOUND THEN
  IF c.event_sequence<>p_sequence OR c.event_hash<>p_hash OR c.lease_owner<>p_owner OR c.previous_state_sha256<>p_previous OR c.state_sha256<>p_state OR c.receipt_sequence<>p_receipt OR c.checkpoint_sequence<>p_checkpoint OR c.references_json<>p_refs OR c.idle_recovery<>p_idle_recovery THEN RAISE EXCEPTION 'conflicting publication completion' USING ERRCODE='AP001'; END IF;
  RETURN true;
 END IF;
 IF NOT t.active OR t.expires_at<=clock_timestamp() OR t.fence<>p_fence OR t.lease_sequence<>p_sequence OR t.lease_event_hash<>p_hash OR t.lease_owner<>p_owner THEN RAISE EXCEPTION 'publication lease lost' USING ERRCODE='AP006'; END IF;
 IF t.checkpoint_sequence>0 AND (t.checkpoint_sequence=9223372036854775807 OR p_checkpoint<>t.checkpoint_sequence+1 OR p_previous<>t.state_sha256) THEN RAISE EXCEPTION 'publication accepted-state predecessor differs' USING ERRCODE='AP001'; END IF;
 IF p_sequence=0 THEN
  IF p_receipt<>t.completed_sequence OR EXISTS(SELECT 1 FROM auditproof.events WHERE tenant_id=p_tenant AND sequence>t.completed_sequence) OR EXISTS(SELECT 1 FROM auditproof.publication_work WHERE tenant_id=p_tenant AND state<>'completed') THEN RAISE EXCEPTION 'idle lease now has pending event work' USING ERRCODE='AP001'; END IF;
 ELSE
  IF t.completed_sequence=9223372036854775807 OR p_sequence<>t.completed_sequence+1 OR (NOT p_idle_recovery AND p_receipt<>p_sequence) OR (p_idle_recovery AND p_receipt<>t.completed_sequence) THEN RAISE EXCEPTION 'publication completion is not contiguous' USING ERRCODE='AP001'; END IF;
  SELECT e.hash_chain,q.event_hash,q.predecessor_sequence,w.state INTO event_hash,task_hash,predecessor,work_state
  FROM auditproof.events e JOIN auditproof.publication_tasks q ON q.tenant_id=e.tenant_id AND q.event_sequence=e.sequence AND q.task_kind='head_receipt'
  JOIN auditproof.publication_work w ON w.tenant_id=q.tenant_id AND w.event_sequence=q.event_sequence AND w.task_kind=q.task_kind
  WHERE e.tenant_id=p_tenant AND e.sequence=p_sequence FOR UPDATE OF w;
  IF NOT FOUND OR event_hash IS DISTINCT FROM p_hash OR task_hash IS DISTINCT FROM p_hash OR predecessor IS DISTINCT FROM t.completed_sequence OR work_state IS DISTINCT FROM 'leased' THEN RAISE EXCEPTION 'publication completion task/event differs' USING ERRCODE='AP001'; END IF;
  SELECT pending_count INTO pending FROM auditproof.publication_admission WHERE id=1 FOR UPDATE;
  IF NOT FOUND OR pending<1 THEN RAISE EXCEPTION 'publication accounting is inconsistent' USING ERRCODE='AP001'; END IF;
 END IF;
 RETURN false;
EXCEPTION WHEN data_exception THEN RAISE EXCEPTION 'invalid publication completion encoding' USING ERRCODE='AP004';
END $check$;
CREATE FUNCTION auditproof.record_publication_v1(p_tenant text,p_sequence bigint,p_hash text,p_owner text,p_fence bigint,p_previous text,p_state text,p_receipt bigint,p_checkpoint bigint,p_refs text,p_idle_recovery boolean)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $record$
BEGIN
 IF auditproof.check_publication_completion_v1(p_tenant,p_sequence,p_hash,p_owner,p_fence,p_previous,p_state,p_receipt,p_checkpoint,p_refs,p_idle_recovery) THEN RETURN; END IF;
 INSERT INTO auditproof.publication_completions VALUES(p_tenant,p_fence,p_sequence,p_hash,p_owner,p_previous,p_state,p_receipt,p_checkpoint,p_idle_recovery,p_refs);
 UPDATE auditproof.publication_tenants SET active=false,completed_sequence=p_receipt,checkpoint_sequence=p_checkpoint,state_sha256=p_state WHERE tenant_id=p_tenant;
 IF p_idle_recovery THEN
  UPDATE auditproof.publication_work SET state='pending' WHERE tenant_id=p_tenant AND event_sequence=p_sequence AND task_kind='head_receipt';
 ELSIF p_sequence>0 THEN
  UPDATE auditproof.publication_work SET state='completed' WHERE tenant_id=p_tenant AND event_sequence=p_sequence AND task_kind='head_receipt';
  UPDATE auditproof.publication_admission SET pending_count=pending_count-1 WHERE id=1;
 END IF;
END $record$;

-- Abandon only a currently owned generation. This is not completion and never
-- changes accounting, accepted-state metadata or immutable reconciliation rows.
CREATE FUNCTION auditproof.release_publication_v1(p_tenant text,p_sequence bigint,p_hash text,p_owner text,p_fence bigint)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $release$
DECLARE t auditproof.publication_tenants%ROWTYPE; changed bigint;
BEGIN
 IF p_tenant IS NULL OR octet_length(p_tenant) NOT BETWEEN 1 AND 128 OR btrim(p_tenant)='' OR p_tenant~'[\x01-\x1f\x7f]' OR p_sequence IS NULL OR p_sequence<0 OR p_hash IS NULL OR (p_sequence=0 AND p_hash<>'') OR (p_sequence>0 AND p_hash!~'^v2:[A-Za-z0-9_-]{43}$') OR p_owner IS NULL OR p_owner!~'^[0-9a-f]{64}$' OR p_fence IS NULL OR p_fence<=0 THEN RAISE EXCEPTION 'invalid publication release' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 SELECT * INTO t FROM auditproof.publication_tenants WHERE tenant_id=p_tenant FOR UPDATE;
 IF NOT FOUND OR NOT t.active OR t.expires_at<=clock_timestamp() OR t.fence<>p_fence OR t.lease_sequence<>p_sequence OR t.lease_event_hash<>p_hash OR t.lease_owner<>p_owner THEN RAISE EXCEPTION 'publication lease lost' USING ERRCODE='AP006'; END IF;
 IF p_sequence>0 THEN
  UPDATE auditproof.publication_work SET state='pending' WHERE tenant_id=p_tenant AND event_sequence=p_sequence AND task_kind='head_receipt' AND state='leased';
  GET DIAGNOSTICS changed=ROW_COUNT;
  IF changed<>1 THEN RAISE EXCEPTION 'publication release task differs' USING ERRCODE='AP001'; END IF;
 END IF;
 UPDATE auditproof.publication_tenants SET active=false WHERE tenant_id=p_tenant;
END $release$;

DO $functions$
DECLARE sig text;
BEGIN
 FOREACH sig IN ARRAY ARRAY['release_publication_v1(text,bigint,text,text,bigint)','claim_publication_v1(text,text,bigint)','renew_publication_v1(text,bigint,text,text,bigint,bigint)','check_publication_completion_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)','record_publication_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)'] LOOP
 EXECUTE 'ALTER FUNCTION auditproof.'||sig||' OWNER TO auditproof_owner';
 EXECUTE 'REVOKE ALL ON FUNCTION auditproof.'||sig||' FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher';
 EXECUTE 'GRANT EXECUTE ON FUNCTION auditproof.'||sig||' TO auditproof_publisher';
 END LOOP;
END $functions$;
