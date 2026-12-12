-- Refuse adoption of events that occupied the newly reserved approval action.
DO $reserved$
BEGIN
 IF EXISTS(SELECT 1 FROM auditproof.events WHERE action='finance.approval.accepted' OR event_id LIKE 'finance:approval:%') THEN
  RAISE EXCEPTION 'existing events occupy reserved approval namespace; explicit migration review required';
 END IF;
END $reserved$;
-- Approvals are separate versioned evidence; existing source/run/review bytes
-- and migration checksums remain unchanged.
CREATE TABLE auditproof.finance_approvals (
 tenant_id text NOT NULL, id uuid NOT NULL, run_id uuid NOT NULL,
 review_head_sha256 text NOT NULL, manifest bytea NOT NULL,
 manifest_sha256 text NOT NULL CHECK(manifest_sha256=encode(sha256(manifest),'hex')),
 event_sequence bigint NOT NULL,
 PRIMARY KEY(tenant_id,id),
 FOREIGN KEY(tenant_id,run_id) REFERENCES auditproof.finance_runs(tenant_id,id),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence),
 CHECK(octet_length(manifest)<=2097152),
 CHECK(review_head_sha256='' OR review_head_sha256 ~ '^[0-9a-f]{64}$')
);
CREATE TABLE auditproof.finance_approval_commands (
 tenant_id text NOT NULL, request_id text NOT NULL CHECK(auditproof.finance_text(request_id,128)),
 request_digest bytea NOT NULL CHECK(octet_length(request_digest)=32), approval_id uuid NOT NULL,
 PRIMARY KEY(tenant_id,request_id),
 FOREIGN KEY(tenant_id,approval_id) REFERENCES auditproof.finance_approvals(tenant_id,id)
);
DO $guards$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['finance_approvals','finance_approval_commands'] LOOP
  EXECUTE format('ALTER TABLE auditproof.%I OWNER TO auditproof_owner',t);
  EXECUTE format('REVOKE ALL ON auditproof.%I FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher',t);
  EXECUTE format('GRANT SELECT ON auditproof.%I TO auditproof_app,auditproof_reader',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_rows BEFORE UPDATE OR DELETE ON auditproof.%I FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_table BEFORE TRUNCATE ON auditproof.%I FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_rows',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_table',t);
 END LOOP;
END $guards$;
CREATE FUNCTION auditproof.accept_approval_v1(
 p_tenant text,p_sequence bigint,p_event_id text,p_actor text,p_action text,p_resource text,p_occurred_at timestamptz,p_data text,p_event_hash text,p_expected_previous_hash text,
 p_request_id text,p_request_digest bytea,p_manifest bytea
) RETURNS TABLE(resource_id uuid,event_sequence bigint,replay boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $approval$
DECLARE d jsonb; e jsonb; item jsonb; r jsonb; inv jsonb; pay jsonb; latest_head text; rid uuid; old_id uuid; old_digest bytea; old_seq bigint; proposal jsonb; disposition jsonb; expected_count bigint; entry_count bigint; previous_key text:=''; item_key text;
BEGIN
 IF p_manifest IS NULL OR octet_length(p_manifest)>2097152 OR NOT auditproof.finance_text(p_tenant,128) OR NOT auditproof.finance_text(p_actor,128) OR NOT auditproof.finance_text(p_request_id,128) OR p_request_digest IS NULL OR octet_length(p_request_digest)<>32 THEN RAISE EXCEPTION 'invalid approval input' USING ERRCODE='AP004'; END IF;
 d:=convert_from(p_manifest,'UTF8')::jsonb;
 IF NOT auditproof.finance_keys(d,ARRAY['format','tenant_id','id','principal_id','run_id','run_sha256','review_head_sha256','reason'],ARRAY[]::text[],ARRAY[]::text[],ARRAY['entries'])
 OR d->>'format' IS DISTINCT FROM 'auditproof-finance-approval-v1' OR d->>'tenant_id' IS DISTINCT FROM p_tenant OR d->>'principal_id' IS DISTINCT FROM p_actor
 OR NOT auditproof.finance_uuid(d->>'id') OR NOT auditproof.finance_uuid(d->>'run_id') OR (d->>'run_sha256') !~ '^[0-9a-f]{64}$'
 OR ((d->>'review_head_sha256')<>'' AND (d->>'review_head_sha256') !~ '^[0-9a-f]{64}$') OR NOT auditproof.finance_text(d->>'reason',2000) OR jsonb_array_length(d->'entries')>2000 THEN RAISE EXCEPTION 'invalid approval manifest' USING ERRCODE='AP004'; END IF;
 rid:=(d->>'id')::uuid; e:=p_data::jsonb;
 IF p_resource IS DISTINCT FROM rid::text OR p_action IS DISTINCT FROM 'finance.approval.accepted'
 OR p_event_id IS DISTINCT FROM 'finance:approval:'||encode(sha256(convert_to(p_request_id,'UTF8')),'hex')
 OR e IS DISTINCT FROM jsonb_build_object('finance_format','auditproof-finance-event-v1','kind','approval','id',rid::text,'principal_id',p_actor,'manifest_sha256',encode(sha256(p_manifest),'hex'))
 OR p_request_digest IS DISTINCT FROM sha256(convert_to('auditproof-finance-approval-request-v1','UTF8')||decode('00','hex')||convert_to(replace(convert_from(p_manifest,'UTF8'),'"id":"'||rid::text||'"','"id":""'),'UTF8')) THEN RAISE EXCEPTION 'approval event binding mismatch' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 SELECT c.approval_id,c.request_digest,a.event_sequence INTO old_id,old_digest,old_seq FROM auditproof.finance_approval_commands c JOIN auditproof.finance_approvals a ON a.tenant_id=c.tenant_id AND a.id=c.approval_id WHERE c.tenant_id=p_tenant AND c.request_id=p_request_id;
 IF FOUND THEN
  IF old_digest<>p_request_digest THEN RAISE EXCEPTION 'approval request conflict' USING ERRCODE='AP003'; END IF;
  RETURN QUERY SELECT old_id,old_seq,true; RETURN;
 END IF;
 SELECT convert_from(manifest,'UTF8')::jsonb INTO r FROM auditproof.finance_runs WHERE tenant_id=p_tenant AND id=(d->>'run_id')::uuid AND manifest_sha256=d->>'run_sha256';
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown approval run' USING ERRCODE='AP004'; END IF;
 SELECT convert_from(manifest,'UTF8')::jsonb INTO inv FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND id=(r->>'invoice_source_id')::uuid;
 SELECT convert_from(manifest,'UTF8')::jsonb INTO pay FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND id=(r->>'payment_source_id')::uuid;
 IF inv IS NULL OR pay IS NULL THEN RAISE EXCEPTION 'missing approval inputs' USING ERRCODE='AP001'; END IF;
 IF p_actor IN(r->>'principal_id',inv->>'principal_id',pay->>'principal_id') THEN RAISE EXCEPTION 'approval separation required' USING ERRCODE='AP106'; END IF;
 SELECT manifest_sha256 INTO latest_head FROM auditproof.finance_reviews WHERE tenant_id=p_tenant AND run_id=(d->>'run_id')::uuid ORDER BY version DESC LIMIT 1;
 IF d->>'review_head_sha256' IS DISTINCT FROM coalesce(latest_head,'') THEN RAISE EXCEPTION 'review head conflict' USING ERRCODE='AP003'; END IF;
 SELECT count(*) INTO expected_count FROM jsonb_array_elements(r->'rows') x WHERE
 (x->>'source_type'='invoice' AND (inv->'rows'->((x->>'ordinal')::int-1)->>'date')>=r->>'invoice_from' AND (inv->'rows'->((x->>'ordinal')::int-1)->>'date')<r->>'invoice_to' AND (x->>'status'<>'exact' OR jsonb_array_length(x->'flags')>0))
 OR (x->>'source_type'='payment' AND (pay->'rows'->((x->>'ordinal')::int-1)->>'date')<r->>'payments_before' AND x->>'status'<>'out_of_scope' AND (x->>'status'<>'applied' OR jsonb_array_length(x->'flags')>0));
 entry_count:=jsonb_array_length(d->'entries');
 IF entry_count<>expected_count THEN RAISE EXCEPTION 'incomplete approval scope' USING ERRCODE='AP107'; END IF;
 FOR item IN SELECT value FROM jsonb_array_elements(d->'entries') LOOP
  IF NOT auditproof.finance_keys(item,ARRAY['source_type','proposal_id','proposal_principal_id','disposition_id','disposition_principal_id','decision'],ARRAY['ordinal'],ARRAY[]::text[],ARRAY[]::text[])
  OR item->>'source_type' NOT IN('invoice','payment') OR NOT auditproof.finance_uuid(item->>'proposal_id') OR NOT auditproof.finance_uuid(item->>'disposition_id') THEN RAISE EXCEPTION 'invalid approval entry' USING ERRCODE='AP004'; END IF;
  item_key:=item->>'source_type'||lpad(item->>'ordinal',4,'0');
  IF item_key<=previous_key THEN RAISE EXCEPTION 'approval entry order' USING ERRCODE='AP004'; END IF; previous_key:=item_key;
  IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(r->'rows') x WHERE x->>'source_type'=item->>'source_type' AND x->>'ordinal'=item->>'ordinal' AND
   ((x->>'source_type'='invoice' AND (inv->'rows'->((x->>'ordinal')::int-1)->>'date')>=r->>'invoice_from' AND (inv->'rows'->((x->>'ordinal')::int-1)->>'date')<r->>'invoice_to' AND (x->>'status'<>'exact' OR jsonb_array_length(x->'flags')>0)) OR
   (x->>'source_type'='payment' AND (pay->'rows'->((x->>'ordinal')::int-1)->>'date')<r->>'payments_before' AND x->>'status'<>'out_of_scope' AND (x->>'status'<>'applied' OR jsonb_array_length(x->'flags')>0)))) THEN RAISE EXCEPTION 'invalid approval target' USING ERRCODE='AP004'; END IF;
  SELECT convert_from(manifest,'UTF8')::jsonb INTO proposal FROM auditproof.finance_reviews WHERE tenant_id=p_tenant AND run_id=(d->>'run_id')::uuid AND kind='proposal' AND source_type=item->>'source_type' AND ordinal=(item->>'ordinal')::int ORDER BY version DESC LIMIT 1;
  SELECT convert_from(manifest,'UTF8')::jsonb INTO disposition FROM auditproof.finance_reviews WHERE tenant_id=p_tenant AND run_id=(d->>'run_id')::uuid AND kind='disposition' AND proposal_id=(proposal->>'id')::uuid ORDER BY version DESC LIMIT 1;
  IF proposal IS NULL OR disposition IS NULL OR item->>'proposal_id' IS DISTINCT FROM proposal->>'id' OR item->>'proposal_principal_id' IS DISTINCT FROM proposal->>'principal_id'
  OR item->>'disposition_id' IS DISTINCT FROM disposition->>'id' OR item->>'disposition_principal_id' IS DISTINCT FROM disposition->>'principal_id' OR item->>'decision' IS DISTINCT FROM disposition->>'decision' THEN RAISE EXCEPTION 'incomplete approval disposition' USING ERRCODE='AP107'; END IF;
  IF p_actor=proposal->>'principal_id' THEN RAISE EXCEPTION 'approval separation required' USING ERRCODE='AP106'; END IF;
 END LOOP;
 PERFORM auditproof.append_event_v1(p_tenant,p_sequence,p_event_id,p_actor,p_action,p_resource,p_occurred_at,p_data,p_event_hash,p_expected_previous_hash);
 INSERT INTO auditproof.finance_approvals VALUES(p_tenant,rid,(d->>'run_id')::uuid,d->>'review_head_sha256',p_manifest,encode(sha256(p_manifest),'hex'),p_sequence);
 INSERT INTO auditproof.finance_approval_commands VALUES(p_tenant,p_request_id,p_request_digest,rid);
 RETURN QUERY SELECT rid,p_sequence,false;
EXCEPTION WHEN data_exception OR check_violation OR foreign_key_violation OR not_null_violation THEN RAISE EXCEPTION 'invalid approval relationship or payload' USING ERRCODE='AP004';
WHEN unique_violation THEN RAISE EXCEPTION 'approval identity conflict' USING ERRCODE='AP003';
END $approval$;
ALTER FUNCTION auditproof.accept_approval_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.accept_approval_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea) FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT EXECUTE ON FUNCTION auditproof.accept_approval_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea) TO auditproof_app;
