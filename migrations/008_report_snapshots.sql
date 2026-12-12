-- Snapshot manifests have a separate namespace and compact committed events.
DO $guard$ BEGIN
 IF EXISTS(SELECT 1 FROM auditproof.events WHERE action='report.snapshot.issued' OR event_id LIKE 'report-version:%') THEN
  RAISE EXCEPTION 'existing events occupy report snapshot namespace; explicit migration review required';
 END IF;
END $guard$;
CREATE TABLE auditproof.report_snapshots (
 tenant_id text NOT NULL,id uuid NOT NULL,capture_id uuid NOT NULL,version integer NOT NULL CHECK(version BETWEEN 1 AND 20),
 manifest bytea NOT NULL CHECK(octet_length(manifest)<=2097152),manifest_sha256 text NOT NULL CHECK(manifest_sha256=encode(sha256(manifest),'hex')),
 event_sequence bigint NOT NULL,PRIMARY KEY(tenant_id,id),UNIQUE(tenant_id,capture_id,version),UNIQUE(tenant_id,event_sequence),
 FOREIGN KEY(tenant_id,capture_id) REFERENCES auditproof.report_captures(tenant_id,id),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence)
);
CREATE TABLE auditproof.report_commands (
 tenant_id text NOT NULL,request_id text NOT NULL,report_id uuid NOT NULL,command bytea NOT NULL CHECK(octet_length(command)<=4096),
 command_sha256 text NOT NULL CHECK(command_sha256=encode(sha256(command),'hex')),
 PRIMARY KEY(tenant_id,request_id),UNIQUE(tenant_id,report_id),
 FOREIGN KEY(tenant_id,report_id) REFERENCES auditproof.report_snapshots(tenant_id,id)
);
DO $guards$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['report_snapshots','report_commands'] LOOP
  EXECUTE format('ALTER TABLE auditproof.%I OWNER TO auditproof_owner',t);
  EXECUTE format('REVOKE ALL ON auditproof.%I FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher',t);
  EXECUTE format('GRANT SELECT ON auditproof.%I TO auditproof_app,auditproof_reader',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_rows BEFORE UPDATE OR DELETE ON auditproof.%I FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_table BEFORE TRUNCATE ON auditproof.%I FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_rows',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_table',t);
 END LOOP;
END $guards$;
CREATE FUNCTION auditproof.accept_report_snapshot_v1(
 p_tenant text,p_sequence bigint,p_event_id text,p_actor text,p_action text,p_resource text,p_occurred_at timestamptz,p_data text,p_event_hash text,p_expected_previous_hash text,p_manifest bytea,p_command bytea
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $snapshot$
DECLARE d jsonb;c jsonb;sel jsonb;period jsonb;cmd jsonb;parent jsonb;parent_hash text;rid uuid;cid uuid;head_seq bigint;head_hash text;inv_id text;pay_id text;inv_hash text;pay_hash text;v integer;summary jsonb;k text;bucket jsonb;
BEGIN
 IF p_manifest IS NULL OR octet_length(p_manifest)>2097152 OR p_command IS NULL OR octet_length(p_command)>4096 THEN RAISE EXCEPTION 'invalid report size' USING ERRCODE='AP004';END IF;
 IF NOT (convert_from(p_manifest,'UTF8') IS JSON OBJECT WITH UNIQUE KEYS) OR NOT (convert_from(p_command,'UTF8') IS JSON OBJECT WITH UNIQUE KEYS) THEN RAISE EXCEPTION 'duplicate report keys' USING ERRCODE='AP004';END IF;
 d:=convert_from(p_manifest,'UTF8')::jsonb;cmd:=convert_from(p_command,'UTF8')::jsonb;
 IF NOT auditproof.finance_keys(d-ARRAY['period','selection','run','summary','exception_count'],ARRAY['format','tenant_id','id','principal_id','capture_id','request_id','previous_id','previous_sha256','reason','issued_at','status','review_status'],ARRAY['version'],ARRAY[]::text[],ARRAY[]::text[])
  OR d->>'format' IS DISTINCT FROM 'auditproof-financial-report-v1' OR d->>'tenant_id' IS DISTINCT FROM p_tenant OR d->>'principal_id' IS DISTINCT FROM p_actor
  OR NOT auditproof.finance_uuid(d->>'id') OR substring(d->>'id',15,1)<>'7' OR NOT auditproof.finance_uuid(d->>'capture_id') OR NOT auditproof.finance_text(d->>'request_id',128)
  OR (d->>'issued_at')::timestamptz IS DISTINCT FROM p_occurred_at OR d->>'review_status' IS DISTINCT FROM 'not_assessed'
  OR p_action IS DISTINCT FROM 'report.snapshot.issued' OR p_resource IS DISTINCT FROM d->>'id' OR p_event_id IS DISTINCT FROM 'report-version:'||(d->>'id')
  OR p_data::jsonb IS DISTINCT FROM jsonb_build_object('report_format','auditproof-report-event-v1','id',d->>'id','principal_id',p_actor,'capture_id',d->>'capture_id','manifest_sha256',encode(sha256(p_manifest),'hex'))
  OR cmd IS DISTINCT FROM jsonb_build_object('request_id',d->>'request_id','capture_id',d->>'capture_id','expected_previous_sha256',d->>'previous_sha256','reason',d->>'reason','principal_id',p_actor)
 THEN RAISE EXCEPTION 'invalid report binding' USING ERRCODE='AP004';END IF;
 rid:=(d->>'id')::uuid;cid:=(d->>'capture_id')::uuid;v:=(d->>'version')::integer;sel:=d->'selection';period:=d->'period';
 IF NOT auditproof.finance_keys(sel-'missing_input',ARRAY['captured_at','watermark_hash','invoice_source_id','payment_source_id','invoice_manifest_sha256','payment_manifest_sha256'],ARRAY['watermark_sequence'],ARRAY[]::text[],ARRAY[]::text[]) OR jsonb_typeof(sel->'missing_input') IS DISTINCT FROM 'boolean'
  OR NOT auditproof.finance_keys(period,ARRAY['kind','timezone','from','to','payments_before','close_at'],ARRAY[]::text[],ARRAY[]::text[],ARRAY[]::text[])
  OR (sel->>'captured_at')::timestamptz>p_occurred_at
 THEN RAISE EXCEPTION 'invalid report selection' USING ERRCODE='AP004';END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 SELECT convert_from(payload,'UTF8')::jsonb INTO c FROM auditproof.report_captures WHERE tenant_id=p_tenant AND id=cid;
 IF c IS NULL OR period IS DISTINCT FROM jsonb_build_object('kind',c->>'kind','timezone',c->>'timezone','from',c->>'from','to',c->>'to','payments_before',c->>'payments_before','close_at',c->>'close_at') OR (c->>'captured_at')::timestamptz>p_occurred_at THEN RAISE EXCEPTION 'unknown report capture' USING ERRCODE='AP004';END IF;
 SELECT convert_from(manifest,'UTF8')::jsonb,manifest_sha256 INTO parent,parent_hash FROM auditproof.report_snapshots WHERE tenant_id=p_tenant AND capture_id=cid ORDER BY version DESC LIMIT 1;
 IF parent IS NULL THEN
  IF v<>1 OR d->>'previous_id'<>'' OR d->>'previous_sha256'<>'' OR d->>'reason'<>'' OR sel IS DISTINCT FROM (c-ARRAY['report_format','id','schedule_id','tenant_id','from','to','payments_before','timezone','kind','close_at']) THEN RAISE EXCEPTION 'initial report mismatch' USING ERRCODE='AP003';END IF;
 ELSE
  IF v<>(parent->>'version')::integer+1 OR v>20 OR d->>'previous_id' IS DISTINCT FROM parent->>'id' OR d->>'previous_sha256' IS DISTINCT FROM parent_hash THEN RAISE EXCEPTION 'stale report parent' USING ERRCODE='AP003';END IF;
  IF NOT auditproof.finance_text(d->>'reason',2000) OR (sel->>'captured_at')::timestamptz IS DISTINCT FROM p_occurred_at THEN RAISE EXCEPTION 'amendment reason or time' USING ERRCODE='AP004';END IF;
  SELECT sequence,hash_chain INTO head_seq,head_hash FROM auditproof.events WHERE tenant_id=p_tenant ORDER BY sequence DESC LIMIT 1;
  IF (sel->>'watermark_sequence')::bigint IS DISTINCT FROM head_seq OR sel->>'watermark_hash' IS DISTINCT FROM head_hash THEN RAISE EXCEPTION 'amendment watermark mismatch' USING ERRCODE='AP004';END IF;
  SELECT id::text,manifest_sha256 INTO inv_id,inv_hash FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND source_type='invoice' ORDER BY event_sequence DESC LIMIT 1;
  SELECT id::text,manifest_sha256 INTO pay_id,pay_hash FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND source_type='payment' ORDER BY event_sequence DESC LIMIT 1;
  IF sel->>'invoice_source_id' IS DISTINCT FROM coalesce(inv_id,'') OR sel->>'payment_source_id' IS DISTINCT FROM coalesce(pay_id,'') OR sel->>'invoice_manifest_sha256' IS DISTINCT FROM coalesce(inv_hash,'') OR sel->>'payment_manifest_sha256' IS DISTINCT FROM coalesce(pay_hash,'') THEN RAISE EXCEPTION 'amendment source mismatch' USING ERRCODE='AP004';END IF;
 END IF;
 IF (sel->>'missing_input')::boolean IS DISTINCT FROM (sel->>'invoice_source_id'='' OR sel->>'payment_source_id'='') THEN RAISE EXCEPTION 'missing input mismatch' USING ERRCODE='AP004';END IF;
 IF (sel->>'missing_input')::boolean THEN
  IF d->>'status' IS DISTINCT FROM 'missing_input' OR d->'run' IS DISTINCT FROM 'null'::jsonb OR d->'summary' IS DISTINCT FROM 'null'::jsonb OR d->'exception_count' IS DISTINCT FROM 'null'::jsonb THEN RAISE EXCEPTION 'invalid missing report' USING ERRCODE='AP004';END IF;
 ELSE
  IF d->>'status' IS DISTINCT FROM 'unapproved' OR jsonb_typeof(d->'run') IS DISTINCT FROM 'object' OR jsonb_typeof(d->'summary') IS DISTINCT FROM 'object' OR jsonb_typeof(d->'exception_count') IS DISTINCT FROM 'number' OR (d->>'exception_count')::integer NOT BETWEEN 0 AND 2000
   OR NOT auditproof.finance_document_valid(convert_to((d->'run')::text,'UTF8'))
   OR d->'run'->>'format' IS DISTINCT FROM 'auditproof-finance-run-v1' OR d->'run'->>'id' IS DISTINCT FROM d->>'id' OR d->'run'->>'tenant_id' IS DISTINCT FROM p_tenant OR d->'run'->>'principal_id' IS DISTINCT FROM p_actor
   OR d->'run'->>'invoice_source_id' IS DISTINCT FROM sel->>'invoice_source_id' OR d->'run'->>'payment_source_id' IS DISTINCT FROM sel->>'payment_source_id' OR d->'run'->>'invoice_manifest_sha256' IS DISTINCT FROM sel->>'invoice_manifest_sha256' OR d->'run'->>'payment_manifest_sha256' IS DISTINCT FROM sel->>'payment_manifest_sha256'
   OR d->'run'->>'invoice_from' IS DISTINCT FROM period->>'from' OR d->'run'->>'invoice_to' IS DISTINCT FROM period->>'to' OR d->'run'->>'payments_before' IS DISTINCT FROM period->>'payments_before' OR d->'run'->>'rule_version' IS DISTINCT FROM 'invoice-payment-v1' OR jsonb_typeof(d->'run'->'rows') IS DISTINCT FROM 'array' OR jsonb_array_length(d->'run'->'rows')>2000
  THEN RAISE EXCEPTION 'invalid computed report' USING ERRCODE='AP004';END IF;
  summary:=d->'summary';
  IF NOT auditproof.finance_keys(summary-ARRAY['invoice_buckets','payment_buckets'],ARRAY['due_paise','applied_paise','variance_paise','positive_variance_paise','overpayment_paise'],ARRAY['invoice_rows','payment_rows'],ARRAY[]::text[],ARRAY[]::text[])
   OR (summary->>'invoice_rows')::integer>1000 OR (summary->>'payment_rows')::integer>1000
   OR jsonb_typeof(summary->'invoice_buckets') IS DISTINCT FROM 'object' OR (SELECT array_agg(key ORDER BY key) FROM jsonb_object_keys(summary->'invoice_buckets') key) IS DISTINCT FROM ARRAY['ambiguous','exact','out_of_scope','overpaid','partial','unpaid']
   OR jsonb_typeof(summary->'payment_buckets') IS DISTINCT FROM 'object' OR (SELECT array_agg(key ORDER BY key) FROM jsonb_object_keys(summary->'payment_buckets') key) IS DISTINCT FROM ARRAY['ambiguous','applied','duplicate','excluded_cutoff','out_of_scope','unallocated','unmatched']
  THEN RAISE EXCEPTION 'invalid report summary' USING ERRCODE='AP004';END IF;
  FOREACH k IN ARRAY ARRAY['due_paise','applied_paise','variance_paise','positive_variance_paise','overpayment_paise'] LOOP
   IF (summary->>k)!~'^(0|-?[1-9][0-9]{0,16})$' OR abs((summary->>k)::numeric)>99999999999999000 OR (k<>'variance_paise' AND (summary->>k)::numeric<0) THEN RAISE EXCEPTION 'invalid summary amount' USING ERRCODE='AP004';END IF;
  END LOOP;
  FOR bucket IN SELECT value FROM jsonb_each(summary->'invoice_buckets') UNION ALL SELECT value FROM jsonb_each(summary->'payment_buckets') LOOP
   IF NOT auditproof.finance_keys(bucket,ARRAY['raw_paise'],ARRAY['count'],ARRAY[]::text[],ARRAY[]::text[]) OR (bucket->>'count')::integer>1000 OR (bucket->>'raw_paise')!~'^(0|[1-9][0-9]{0,16})$' OR (bucket->>'raw_paise')::numeric>99999999999999000 THEN RAISE EXCEPTION 'invalid summary bucket' USING ERRCODE='AP004';END IF;
  END LOOP;

 END IF;
 PERFORM pg_advisory_xact_lock(4707761634006376455);
 IF (SELECT count(*) FROM auditproof.report_snapshots WHERE tenant_id=p_tenant)>=1000 OR (SELECT count(*) FROM auditproof.report_snapshots)>=10000 THEN RAISE EXCEPTION 'report capacity' USING ERRCODE='AP002';END IF;
 PERFORM auditproof.append_event_v1(p_tenant,p_sequence,p_event_id,p_actor,p_action,p_resource,p_occurred_at,p_data,p_event_hash,p_expected_previous_hash);
 INSERT INTO auditproof.report_snapshots VALUES(p_tenant,rid,cid,v,p_manifest,encode(sha256(p_manifest),'hex'),p_sequence);
 INSERT INTO auditproof.report_commands VALUES(p_tenant,d->>'request_id',rid,p_command,encode(sha256(p_command),'hex'));
EXCEPTION WHEN data_exception OR check_violation OR foreign_key_violation OR not_null_violation THEN RAISE EXCEPTION 'invalid report relationship' USING ERRCODE='AP004';
WHEN unique_violation THEN RAISE EXCEPTION 'report identity conflict' USING ERRCODE='AP003';
END $snapshot$;
ALTER FUNCTION auditproof.accept_report_snapshot_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea,bytea) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.accept_report_snapshot_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea,bytea) FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT EXECUTE ON FUNCTION auditproof.accept_report_snapshot_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea,bytea) TO auditproof_app;
