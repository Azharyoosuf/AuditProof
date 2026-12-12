-- New report namespaces cannot silently adopt previously accepted generic data.
DO $guard$ BEGIN
 IF EXISTS(SELECT 1 FROM auditproof.events WHERE action IN ('report.schedule.created','report.period.captured') OR event_id LIKE 'report:%') THEN
  RAISE EXCEPTION 'existing events occupy report namespace; explicit migration review required';
 END IF;
END $guard$;
CREATE TABLE auditproof.report_schedules (
 tenant_id text NOT NULL, id uuid NOT NULL, request_id text NOT NULL,
 payload bytea NOT NULL CHECK(octet_length(payload)<=65536), event_sequence bigint NOT NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,request_id),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence)
);
CREATE TABLE auditproof.report_captures (
 tenant_id text NOT NULL, id uuid NOT NULL, schedule_id uuid NOT NULL, period_from text NOT NULL,
 payload bytea NOT NULL CHECK(octet_length(payload)<=65536), event_sequence bigint NOT NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,schedule_id,period_from),
 FOREIGN KEY(tenant_id,schedule_id) REFERENCES auditproof.report_schedules(tenant_id,id),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence)
);
DO $guards$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['report_schedules','report_captures'] LOOP
  EXECUTE format('ALTER TABLE auditproof.%I OWNER TO auditproof_owner',t);
  EXECUTE format('REVOKE ALL ON auditproof.%I FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher',t);
  EXECUTE format('GRANT SELECT ON auditproof.%I TO auditproof_app,auditproof_reader',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_rows BEFORE UPDATE OR DELETE ON auditproof.%I FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_table BEFORE TRUNCATE ON auditproof.%I FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_rows',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_table',t);
 END LOOP;
END $guards$;
CREATE FUNCTION auditproof.accept_report_v1(
 p_tenant text,p_sequence bigint,p_event_id text,p_actor text,p_action text,p_resource text,p_occurred_at timestamptz,p_data text,p_event_hash text,p_expected_previous_hash text,p_payload bytea
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $report$
DECLARE d jsonb; rid uuid; schedule jsonb; expected_from text; head_seq bigint; head_hash text; inv_id text; pay_id text; inv_hash text; pay_hash text;
BEGIN
 IF p_payload IS NULL OR octet_length(p_payload)>65536 OR convert_from(p_payload,'UTF8') IS DISTINCT FROM p_data THEN RAISE EXCEPTION 'invalid report payload' USING ERRCODE='AP004'; END IF;
 d:=p_data::jsonb;
 IF d->>'tenant_id' IS DISTINCT FROM p_tenant OR NOT auditproof.finance_uuid(d->>'id') OR p_resource IS DISTINCT FROM d->>'id' OR p_event_id IS DISTINCT FROM 'report:'||(d->>'id') THEN RAISE EXCEPTION 'invalid report binding' USING ERRCODE='AP004'; END IF;
 rid:=(d->>'id')::uuid;
 IF substring(d->>'id',15,1)<>'7' THEN RAISE EXCEPTION 'report UUID version' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 IF p_action='report.schedule.created' THEN
  IF d->>'report_format' IS DISTINCT FROM 'auditproof-report-schedule-v1' OR d->>'principal_id' IS DISTINCT FROM p_actor OR NOT auditproof.finance_text(d->>'request_id',128) THEN RAISE EXCEPTION 'invalid schedule' USING ERRCODE='AP004'; END IF;
  IF NOT auditproof.finance_keys(d,ARRAY['report_format','id','tenant_id','principal_id','request_id','kind','timezone','anchor','first_from','created_at'],ARRAY[]::text[],ARRAY[]::text[],ARRAY[]::text[])
   OR d->>'kind' NOT IN('week','30_day','year') OR d->>'timezone' IN('','Local') OR NOT EXISTS(SELECT 1 FROM pg_timezone_names WHERE name=d->>'timezone')
   OR NOT auditproof.finance_date(d->>'first_from') OR (d->>'created_at')::timestamptz IS DISTINCT FROM p_occurred_at
   OR (d->>'kind'='week' AND (extract(isodow FROM (d->>'first_from')::date)<>1 OR d->>'anchor'<>''))
   OR (d->>'kind'='year' AND (right(d->>'first_from',5)<>'01-01' OR d->>'anchor'<>''))
   OR (d->>'kind'='30_day' AND (NOT auditproof.finance_date(d->>'anchor') OR ((d->>'first_from')::date-(d->>'anchor')::date)%30<>0))
   OR NOT auditproof.finance_date(to_char((d->>'first_from')::date + CASE d->>'kind' WHEN 'week' THEN interval '7 days' WHEN '30_day' THEN interval '30 days' ELSE interval '1 year' END,'YYYY-MM-DD'))
   OR (((d->>'first_from')::date + CASE d->>'kind' WHEN 'week' THEN interval '7 days' WHEN '30_day' THEN interval '30 days' ELSE interval '1 year' END) AT TIME ZONE (d->>'timezone'))<=p_occurred_at
  THEN RAISE EXCEPTION 'invalid schedule fields' USING ERRCODE='AP004'; END IF;
  PERFORM pg_advisory_xact_lock(4707761634006376454);
  IF (SELECT count(*) FROM auditproof.report_schedules)>=100 OR (SELECT count(*) FROM auditproof.report_schedules WHERE tenant_id=p_tenant)>=10 THEN RAISE EXCEPTION 'schedule capacity' USING ERRCODE='AP002'; END IF;
  PERFORM auditproof.append_event_v1(p_tenant,p_sequence,p_event_id,p_actor,p_action,p_resource,p_occurred_at,p_data,p_event_hash,p_expected_previous_hash);
  INSERT INTO auditproof.report_schedules VALUES(p_tenant,rid,d->>'request_id',p_payload,p_sequence);
 ELSIF p_action='report.period.captured' THEN
  IF d->>'report_format' IS DISTINCT FROM 'auditproof-report-capture-v1' OR NOT auditproof.finance_uuid(d->>'schedule_id') THEN RAISE EXCEPTION 'invalid capture' USING ERRCODE='AP004'; END IF;
  IF NOT auditproof.finance_keys(d-'missing_input',ARRAY['report_format','id','schedule_id','tenant_id','from','to','payments_before','timezone','kind','invoice_source_id','payment_source_id','invoice_manifest_sha256','payment_manifest_sha256','watermark_hash','close_at','captured_at'],ARRAY['watermark_sequence'],ARRAY[]::text[],ARRAY[]::text[]) OR jsonb_typeof(d->'missing_input') IS DISTINCT FROM 'boolean'
   OR (d->>'captured_at')::timestamptz IS DISTINCT FROM p_occurred_at
   OR (d->>'close_at')::timestamptz>p_occurred_at THEN RAISE EXCEPTION 'invalid capture fields' USING ERRCODE='AP004'; END IF;
  SELECT convert_from(payload,'UTF8')::jsonb INTO schedule FROM auditproof.report_schedules WHERE tenant_id=p_tenant AND id=(d->>'schedule_id')::uuid;
  IF schedule IS NULL THEN RAISE EXCEPTION 'unknown schedule' USING ERRCODE='AP004'; END IF;
  SELECT convert_from(payload,'UTF8')::jsonb->>'to' INTO expected_from FROM auditproof.report_captures WHERE tenant_id=p_tenant AND schedule_id=(d->>'schedule_id')::uuid ORDER BY event_sequence DESC LIMIT 1;
  expected_from:=coalesce(expected_from,schedule->>'first_from');
  IF d->>'kind' IS DISTINCT FROM schedule->>'kind' OR d->>'timezone' IS DISTINCT FROM schedule->>'timezone' OR d->>'from' IS DISTINCT FROM expected_from
   OR d->>'to' IS DISTINCT FROM to_char((expected_from::date + CASE schedule->>'kind' WHEN 'week' THEN interval '7 days' WHEN '30_day' THEN interval '30 days' ELSE interval '1 year' END),'YYYY-MM-DD')
   OR NOT auditproof.finance_date(d->>'to') OR d->>'payments_before' IS DISTINCT FROM d->>'to' OR (d->>'close_at')::timestamptz IS DISTINCT FROM ((d->>'to')::date::timestamp AT TIME ZONE (d->>'timezone'))
  THEN RAISE EXCEPTION 'capture period mismatch' USING ERRCODE='AP004'; END IF;
  SELECT sequence,hash_chain INTO head_seq,head_hash FROM auditproof.events WHERE tenant_id=p_tenant ORDER BY sequence DESC LIMIT 1;
  IF (d->>'watermark_sequence')::bigint IS DISTINCT FROM head_seq OR d->>'watermark_hash' IS DISTINCT FROM head_hash THEN RAISE EXCEPTION 'capture watermark mismatch' USING ERRCODE='AP004'; END IF;
  SELECT id::text,manifest_sha256 INTO inv_id,inv_hash FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND source_type='invoice' ORDER BY event_sequence DESC LIMIT 1;
  SELECT id::text,manifest_sha256 INTO pay_id,pay_hash FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND source_type='payment' ORDER BY event_sequence DESC LIMIT 1;
  IF d->>'invoice_source_id' IS DISTINCT FROM coalesce(inv_id,'') OR d->>'payment_source_id' IS DISTINCT FROM coalesce(pay_id,'') OR d->>'invoice_manifest_sha256' IS DISTINCT FROM coalesce(inv_hash,'') OR d->>'payment_manifest_sha256' IS DISTINCT FROM coalesce(pay_hash,'') OR (d->>'missing_input')::boolean IS DISTINCT FROM (inv_id IS NULL OR pay_id IS NULL) THEN RAISE EXCEPTION 'capture selection mismatch' USING ERRCODE='AP004'; END IF;
  IF (SELECT count(*) FROM auditproof.report_captures WHERE tenant_id=p_tenant)>=1000 THEN RAISE EXCEPTION 'capture capacity' USING ERRCODE='AP002'; END IF;
  PERFORM auditproof.append_event_v1(p_tenant,p_sequence,p_event_id,p_actor,p_action,p_resource,p_occurred_at,p_data,p_event_hash,p_expected_previous_hash);
  INSERT INTO auditproof.report_captures VALUES(p_tenant,rid,(d->>'schedule_id')::uuid,d->>'from',p_payload,p_sequence);
 ELSE RAISE EXCEPTION 'invalid report action' USING ERRCODE='AP004'; END IF;
EXCEPTION WHEN data_exception OR check_violation OR foreign_key_violation OR not_null_violation THEN RAISE EXCEPTION 'invalid report relationship' USING ERRCODE='AP004';
WHEN unique_violation THEN RAISE EXCEPTION 'report identity conflict' USING ERRCODE='AP003';
END $report$;
ALTER FUNCTION auditproof.accept_report_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.accept_report_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea) FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT EXECUTE ON FUNCTION auditproof.accept_report_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea) TO auditproof_app;
