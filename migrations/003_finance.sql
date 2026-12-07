-- Internal finance events/IDs cannot be adopted from generic legacy writes.
-- Refuse rather than discard or reinterpret pre-existing accepted history.
DO $reserved_namespace$
BEGIN
 IF EXISTS(SELECT 1 FROM auditproof.events WHERE event_id LIKE 'finance:%' OR action IN ('finance.source.accepted','finance.run.accepted','finance.review.accepted')) THEN
  RAISE EXCEPTION 'existing events occupy reserved finance namespace; explicit migration review required';
 END IF;
END $reserved_namespace$;

-- Structural validation is deliberately separate from financial matching and CSV
-- truth. The SECURITY DEFINER boundary must reject malformed direct SQL calls too.
CREATE FUNCTION auditproof.finance_keys(d jsonb, strings text[], numbers text[], nullable text[], arrays text[]) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $keys$
DECLARE k text;
BEGIN
 IF jsonb_typeof(d) IS DISTINCT FROM 'object' OR (SELECT count(*) FROM jsonb_object_keys(d))<>cardinality(strings)+cardinality(numbers)+cardinality(nullable)+cardinality(arrays) THEN RETURN false; END IF;
 FOREACH k IN ARRAY strings LOOP IF jsonb_typeof(d->k) IS DISTINCT FROM 'string' THEN RETURN false; END IF; END LOOP;
 FOREACH k IN ARRAY numbers LOOP IF jsonb_typeof(d->k) IS DISTINCT FROM 'number' OR (d->>k)!~'^(0|[1-9][0-9]{0,3})$' THEN RETURN false; END IF; END LOOP;
 FOREACH k IN ARRAY nullable LOOP IF jsonb_typeof(d->k) IS NULL OR jsonb_typeof(d->k) NOT IN ('string','null') THEN RETURN false; END IF; END LOOP;
 FOREACH k IN ARRAY arrays LOOP IF jsonb_typeof(d->k) IS DISTINCT FROM 'array' THEN RETURN false; END IF; END LOOP;
 RETURN true;
END $keys$;
CREATE FUNCTION auditproof.finance_uuid(s text) RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $uuid$
 SELECT coalesce(s ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' AND s<>'00000000-0000-0000-0000-000000000000',false)
$uuid$;
CREATE FUNCTION auditproof.finance_date(s text) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog SET DateStyle='ISO,YMD' AS $date$
BEGIN
 RETURN coalesce(s ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' AND s::date::text=s AND s COLLATE "C">='1900-01-01' COLLATE "C",false);
EXCEPTION WHEN data_exception THEN RETURN false;
END $date$;
CREATE FUNCTION auditproof.finance_text(s text,n integer) RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $text$
 SELECT coalesce(octet_length(s) BETWEEN 1 AND n AND btrim(s)<>'' AND s !~ '[[:cntrl:]]',false)
$text$;
CREATE FUNCTION auditproof.finance_source_row_valid(d jsonb,kind text) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $row$
BEGIN
 IF NOT auditproof.finance_keys(d,ARRAY['invoice_id','payment_id','party_id','date','original_amount','amount_paise'],ARRAY['ordinal'],ARRAY[]::text[],ARRAY[]::text[]) THEN RETURN false; END IF;
 IF (d->>'ordinal')::int NOT BETWEEN 1 AND 1000 OR (d->>'party_id')!~'^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$' OR NOT auditproof.finance_date(d->>'date') OR (d->>'original_amount')!~'^(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$' OR (d->>'amount_paise')!~'^[1-9][0-9]{0,13}$' THEN RETURN false; END IF;
 IF (d->>'amount_paise')::numeric<>(d->>'original_amount')::numeric*100 OR (d->>'amount_paise')::numeric>99999999999999 THEN RETURN false; END IF;
 RETURN CASE kind WHEN 'invoice' THEN (d->>'invoice_id')~'^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$' AND d->>'payment_id'=''
 WHEN 'payment' THEN (d->>'payment_id')~'^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$' AND (d->>'invoice_id'='' OR (d->>'invoice_id')~'^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$') ELSE false END;
EXCEPTION WHEN data_exception THEN RETURN false;
END $row$;
CREATE FUNCTION auditproof.finance_result_row_valid(d jsonb) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $row$
DECLARE k text; flag jsonb; prev text:=''; due numeric; applied numeric; variance numeric;
BEGIN
 IF NOT auditproof.finance_keys(d,ARRAY['source_type','status'],ARRAY['ordinal'],ARRAY['due_paise','applied_paise','variance_paise'],ARRAY['flags']) OR (d->>'ordinal')::int NOT BETWEEN 1 AND 1000 THEN RETURN false; END IF;
 FOR flag IN SELECT value FROM jsonb_array_elements(d->'flags') LOOP
  IF jsonb_typeof(flag) IS DISTINCT FROM 'string' OR (flag#>>'{}') NOT IN ('duplicate_invoice_key','duplicate_payment_id','pre_invoice_payment','also_after_cutoff') OR (flag#>>'{}') COLLATE "C"<=prev COLLATE "C" THEN RETURN false; END IF;
  prev:=flag#>>'{}';
 END LOOP;
 FOREACH k IN ARRAY ARRAY['due_paise','applied_paise','variance_paise'] LOOP
  IF jsonb_typeof(d->k)='string' THEN
   IF (d->>k)!~'^(0|-?[1-9][0-9]{0,16})$' OR abs((d->>k)::numeric)>99999999999999000 THEN RETURN false; END IF;
  END IF;
 END LOOP;
 due:=(d->>'due_paise')::numeric;applied:=(d->>'applied_paise')::numeric;variance:=(d->>'variance_paise')::numeric;
 IF d->>'source_type'='invoice' THEN
  IF d->>'status' IN ('ambiguous','out_of_scope') THEN RETURN due IS NULL AND applied IS NULL AND variance IS NULL; END IF;
  IF due IS NULL OR applied IS NULL OR variance IS NULL OR due<=0 OR due>99999999999999 OR applied<0 OR variance<>due-applied THEN RETURN false; END IF;
  RETURN CASE d->>'status' WHEN 'unpaid' THEN applied=0 WHEN 'partial' THEN applied>0 AND variance>0 WHEN 'exact' THEN variance=0 WHEN 'overpaid' THEN variance<0 ELSE false END;
 ELSIF d->>'source_type'='payment' THEN
  IF due IS NOT NULL OR variance IS NOT NULL OR applied IS NULL OR applied<0 OR applied>99999999999999 THEN RETURN false; END IF;
  RETURN CASE WHEN d->>'status'='applied' THEN applied>0 WHEN d->>'status' IN ('duplicate','excluded_cutoff','unallocated','unmatched','ambiguous','out_of_scope') THEN applied=0 ELSE false END;
 END IF;
 RETURN false;
EXCEPTION WHEN data_exception THEN RETURN false;
END $row$;
CREATE FUNCTION auditproof.finance_document_valid(b bytea) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $document$
DECLARE d jsonb; r jsonb; n integer:=0; ni integer:=0; np integer:=0; payment boolean:=false; ai numeric:=0; ap numeric:=0;
BEGIN
 IF b IS NULL OR octet_length(b) NOT BETWEEN 1 AND 2097152 THEN RETURN false; END IF;
 IF NOT (convert_from(b,'UTF8') IS JSON OBJECT WITH UNIQUE KEYS) THEN RETURN false; END IF;
 d:=convert_from(b,'UTF8')::jsonb;
 IF jsonb_typeof(d) IS DISTINCT FROM 'object' OR NOT auditproof.finance_uuid(d->>'id') OR NOT auditproof.finance_text(d->>'tenant_id',128) OR NOT auditproof.finance_text(d->>'principal_id',128) OR (d->>'tenant_id')~'^[[:space:]]|[[:space:]]$' OR (d->>'principal_id')~'^[[:space:]]|[[:space:]]$' THEN RETURN false; END IF;
 CASE d->>'format'
 WHEN 'auditproof-finance-source-v1' THEN
  IF NOT auditproof.finance_keys(d,ARRAY['format','tenant_id','id','principal_id','source_type','parser_version','original_sha256'],ARRAY[]::text[],ARRAY[]::text[],ARRAY['rows']) OR (d->>'source_type') NOT IN ('invoice','payment') OR d->>'parser_version'<>'csv-v1' OR (d->>'original_sha256')!~'^[0-9a-f]{64}$' OR jsonb_array_length(d->'rows')>1000 THEN RETURN false; END IF;
  FOR r IN SELECT value FROM jsonb_array_elements(d->'rows') LOOP
   n:=n+1;
   IF NOT auditproof.finance_source_row_valid(r,d->>'source_type') OR (r->>'ordinal')::int<>n THEN RETURN false; END IF;
  END LOOP;
 WHEN 'auditproof-finance-run-v1' THEN
  IF NOT auditproof.finance_keys(d,ARRAY['format','tenant_id','id','principal_id','invoice_source_id','payment_source_id','invoice_manifest_sha256','payment_manifest_sha256','invoice_from','invoice_to','payments_before','rule_version'],ARRAY[]::text[],ARRAY[]::text[],ARRAY['rows']) OR NOT auditproof.finance_uuid(d->>'invoice_source_id') OR NOT auditproof.finance_uuid(d->>'payment_source_id') OR d->>'invoice_source_id'=d->>'payment_source_id' OR (d->>'invoice_manifest_sha256')!~'^[0-9a-f]{64}$' OR (d->>'payment_manifest_sha256')!~'^[0-9a-f]{64}$' OR d->>'rule_version'<>'invoice-payment-v1' OR NOT auditproof.finance_date(d->>'invoice_from') OR NOT auditproof.finance_date(d->>'invoice_to') OR NOT auditproof.finance_date(d->>'payments_before') OR d->>'invoice_from'>=d->>'invoice_to' OR d->>'invoice_to'>d->>'payments_before' OR jsonb_array_length(d->'rows')>2000 THEN RETURN false; END IF;
  FOR r IN SELECT value FROM jsonb_array_elements(d->'rows') LOOP
   IF NOT auditproof.finance_result_row_valid(r) THEN RETURN false; END IF;
   IF r->>'source_type'='invoice' THEN
    IF payment THEN RETURN false; END IF;
    ni:=ni+1; n:=ni; ai:=ai+coalesce((r->>'applied_paise')::numeric,0);
   ELSE payment:=true;np:=np+1;n:=np;ap:=ap+coalesce((r->>'applied_paise')::numeric,0); END IF;
   IF (r->>'ordinal')::int<>n OR ai>99999999999999000 OR ap>99999999999999000 THEN RETURN false; END IF;
  END LOOP;
 WHEN 'auditproof-finance-review-v1' THEN
  IF NOT auditproof.finance_keys(d,ARRAY['format','tenant_id','id','principal_id','run_id','previous_sha256','kind','proposal_id','source_type','decision','reason'],ARRAY['ordinal'],ARRAY[]::text[],ARRAY[]::text[]) OR NOT auditproof.finance_uuid(d->>'run_id') OR (d->>'previous_sha256'<>'' AND (d->>'previous_sha256')!~'^[0-9a-f]{64}$') OR NOT auditproof.finance_text(d->>'reason',2000) THEN RETURN false; END IF;
  IF NOT ((d->>'source_type'='' AND d->>'ordinal'='0') OR (d->>'source_type' IN ('invoice','payment') AND (d->>'ordinal')::int BETWEEN 1 AND 1000)) THEN RETURN false; END IF;
  IF d->>'kind' IN ('proposal','note') THEN
   IF d->>'proposal_id'<>'' OR d->>'decision'<>'' THEN RETURN false; END IF;
  ELSIF d->>'kind'='disposition' THEN
   IF NOT auditproof.finance_uuid(d->>'proposal_id') OR (d->>'decision') NOT IN ('needs_information','explained','disputed','reviewed') THEN RETURN false; END IF;
  ELSE RETURN false; END IF;
 ELSE RETURN false;
 END CASE;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END $document$;
DO $validation_permissions$
DECLARE sig text;
BEGIN
 FOREACH sig IN ARRAY ARRAY['finance_keys(jsonb,text[],text[],text[],text[])','finance_uuid(text)','finance_date(text)','finance_text(text,integer)','finance_source_row_valid(jsonb,text)','finance_result_row_valid(jsonb)','finance_document_valid(bytea)'] LOOP
  EXECUTE 'ALTER FUNCTION auditproof.'||sig||' OWNER TO auditproof_owner';
  EXECUTE 'REVOKE ALL ON FUNCTION auditproof.'||sig||' FROM PUBLIC,auditproof_app,auditproof_reader';
  -- CHECK constraints need these pure validators for administrator diagnostics;
  -- runtime accepted-table writes remain denied regardless of EXECUTE privilege.
 END LOOP;
END $validation_permissions$;

-- Finance storage primitives; trusted internal model inputs, not CSV ingestion.
CREATE TABLE auditproof.finance_workspaces (tenant_id text PRIMARY KEY CHECK(auditproof.finance_text(tenant_id,128)));
CREATE TABLE auditproof.finance_sources (
 tenant_id text NOT NULL REFERENCES auditproof.finance_workspaces, id uuid NOT NULL,
 source_type text NOT NULL CHECK(source_type IN ('invoice','payment')), parser_version text NOT NULL CHECK(parser_version='csv-v1'),
 original_sha256 text NOT NULL CHECK(original_sha256 ~ '^[0-9a-f]{64}$'), original bytea NOT NULL CHECK(octet_length(original)<=1048576),
 manifest bytea NOT NULL CHECK(auditproof.finance_document_valid(manifest)), manifest_sha256 text NOT NULL,
 event_sequence bigint NOT NULL, PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,id,source_type),
 UNIQUE(tenant_id,source_type,original_sha256,parser_version),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence),
 CHECK((convert_from(manifest,'UTF8')::jsonb)->>'format'='auditproof-finance-source-v1'), CHECK((convert_from(manifest,'UTF8')::jsonb)->>'tenant_id'=tenant_id AND (convert_from(manifest,'UTF8')::jsonb)->>'id'=id::text AND (convert_from(manifest,'UTF8')::jsonb)->>'source_type'=source_type AND (convert_from(manifest,'UTF8')::jsonb)->>'parser_version'=parser_version AND (convert_from(manifest,'UTF8')::jsonb)->>'original_sha256'=original_sha256), CHECK(encode(sha256(original),'hex')=original_sha256), CHECK(encode(sha256(manifest),'hex')=manifest_sha256)
);
CREATE TABLE auditproof.finance_source_rows (
 tenant_id text NOT NULL, source_id uuid NOT NULL, source_type text NOT NULL, ordinal integer NOT NULL CHECK(ordinal BETWEEN 1 AND 1000), row_data jsonb NOT NULL CHECK(auditproof.finance_source_row_valid(row_data,source_type) AND (row_data->>'ordinal')::int=ordinal),
 PRIMARY KEY(tenant_id,source_id,ordinal), UNIQUE(tenant_id,source_id,source_type,ordinal),
 FOREIGN KEY(tenant_id,source_id,source_type) REFERENCES auditproof.finance_sources(tenant_id,id,source_type)
);
CREATE TABLE auditproof.finance_runs (
 tenant_id text NOT NULL REFERENCES auditproof.finance_workspaces, id uuid NOT NULL, invoice_source_id uuid NOT NULL, payment_source_id uuid NOT NULL,
 invoice_type text NOT NULL DEFAULT 'invoice' CHECK(invoice_type='invoice'), payment_type text NOT NULL DEFAULT 'payment' CHECK(payment_type='payment'),
 manifest bytea NOT NULL CHECK(auditproof.finance_document_valid(manifest)), manifest_sha256 text NOT NULL, event_sequence bigint NOT NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,id,invoice_source_id,payment_source_id),
 FOREIGN KEY(tenant_id,invoice_source_id,invoice_type) REFERENCES auditproof.finance_sources(tenant_id,id,source_type),
 FOREIGN KEY(tenant_id,payment_source_id,payment_type) REFERENCES auditproof.finance_sources(tenant_id,id,source_type),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence), CHECK(encode(sha256(manifest),'hex')=manifest_sha256),
 CHECK((convert_from(manifest,'UTF8')::jsonb)->>'format'='auditproof-finance-run-v1' AND (convert_from(manifest,'UTF8')::jsonb)->>'tenant_id'=tenant_id AND (convert_from(manifest,'UTF8')::jsonb)->>'id'=id::text AND (convert_from(manifest,'UTF8')::jsonb)->>'invoice_source_id'=invoice_source_id::text AND (convert_from(manifest,'UTF8')::jsonb)->>'payment_source_id'=payment_source_id::text)
);
CREATE TABLE auditproof.finance_results (
 tenant_id text NOT NULL, run_id uuid NOT NULL, source_id uuid NOT NULL, source_type text NOT NULL CHECK(source_type IN ('invoice','payment')), ordinal integer NOT NULL CHECK(ordinal BETWEEN 1 AND 1000), row_data jsonb NOT NULL CHECK(auditproof.finance_result_row_valid(row_data) AND row_data->>'source_type'=source_type AND (row_data->>'ordinal')::int=ordinal),
 PRIMARY KEY(tenant_id,run_id,source_type,ordinal),
 FOREIGN KEY(tenant_id,run_id) REFERENCES auditproof.finance_runs(tenant_id,id),
 FOREIGN KEY(tenant_id,source_id,source_type,ordinal) REFERENCES auditproof.finance_source_rows(tenant_id,source_id,source_type,ordinal)
);
CREATE TABLE auditproof.finance_reviews (
 tenant_id text NOT NULL, id uuid NOT NULL, run_id uuid NOT NULL, version bigint NOT NULL CHECK(version>0),
 previous_sha256 text NOT NULL, manifest bytea NOT NULL CHECK(auditproof.finance_document_valid(manifest)), manifest_sha256 text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('proposal','disposition','note')), proposal_id uuid, source_type text NOT NULL, ordinal integer NOT NULL, event_sequence bigint NOT NULL,
 CHECK((source_type='' AND ordinal=0) OR (source_type IN ('invoice','payment') AND ordinal BETWEEN 1 AND 1000)),
 CHECK((kind IN ('proposal','note') AND proposal_id IS NULL) OR (kind='disposition' AND proposal_id IS NOT NULL)),
 PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,run_id,id), UNIQUE(tenant_id,run_id,version),
 FOREIGN KEY(tenant_id,run_id) REFERENCES auditproof.finance_runs(tenant_id,id),
 FOREIGN KEY(tenant_id,run_id,proposal_id) REFERENCES auditproof.finance_reviews(tenant_id,run_id,id),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence), CHECK(encode(sha256(manifest),'hex')=manifest_sha256),
 CHECK((convert_from(manifest,'UTF8')::jsonb)->>'format'='auditproof-finance-review-v1' AND (convert_from(manifest,'UTF8')::jsonb)->>'tenant_id'=tenant_id AND (convert_from(manifest,'UTF8')::jsonb)->>'id'=id::text AND (convert_from(manifest,'UTF8')::jsonb)->>'run_id'=run_id::text AND (convert_from(manifest,'UTF8')::jsonb)->>'kind'=kind AND (convert_from(manifest,'UTF8')::jsonb)->>'previous_sha256'=previous_sha256 AND (convert_from(manifest,'UTF8')::jsonb)->>'source_type'=source_type AND ((convert_from(manifest,'UTF8')::jsonb)->>'ordinal')::int=ordinal AND nullif((convert_from(manifest,'UTF8')::jsonb)->>'proposal_id','')::uuid IS NOT DISTINCT FROM proposal_id)
);
CREATE TABLE auditproof.finance_commands (
 tenant_id text NOT NULL, request_id text NOT NULL CHECK(octet_length(request_id) BETWEEN 1 AND 128), request_digest bytea NOT NULL CHECK(octet_length(request_digest)=32),
 kind text NOT NULL, source_id uuid, run_id uuid, review_id uuid, event_sequence bigint NOT NULL,
 PRIMARY KEY(tenant_id,kind,request_id),
 CHECK((kind='source' AND source_id IS NOT NULL AND run_id IS NULL AND review_id IS NULL) OR
       (kind='run' AND source_id IS NULL AND run_id IS NOT NULL AND review_id IS NULL) OR
       (kind='review' AND source_id IS NULL AND run_id IS NULL AND review_id IS NOT NULL)),
 FOREIGN KEY(tenant_id,source_id) REFERENCES auditproof.finance_sources(tenant_id,id),
 FOREIGN KEY(tenant_id,run_id) REFERENCES auditproof.finance_runs(tenant_id,id),
 FOREIGN KEY(tenant_id,review_id) REFERENCES auditproof.finance_reviews(tenant_id,id),
 FOREIGN KEY(tenant_id,event_sequence) REFERENCES auditproof.events(tenant_id,sequence)
);
DO $guards$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['finance_workspaces','finance_sources','finance_source_rows','finance_runs','finance_results','finance_reviews','finance_commands'] LOOP
  EXECUTE format('ALTER TABLE auditproof.%I OWNER TO auditproof_owner',t);
  EXECUTE format('REVOKE ALL ON auditproof.%I FROM PUBLIC,auditproof_app,auditproof_reader',t);
  EXECUTE format('GRANT SELECT ON auditproof.%I TO auditproof_app,auditproof_reader',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_rows BEFORE UPDATE OR DELETE ON auditproof.%I FOR EACH ROW EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('CREATE TRIGGER auditproof_immutable_table BEFORE TRUNCATE ON auditproof.%I FOR EACH STATEMENT EXECUTE FUNCTION auditproof.reject_event_mutation()',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_rows',t);
  EXECUTE format('ALTER TABLE auditproof.%I ENABLE ALWAYS TRIGGER auditproof_immutable_table',t);
 END LOOP;
END $guards$;
CREATE FUNCTION auditproof.accept_finance_v1(
 p_tenant text,p_sequence bigint,p_event_id text,p_actor text,p_action text,p_resource text,p_occurred_at timestamptz,p_data text,p_event_hash text,p_expected_previous_hash text,
 p_request_id text,p_request_digest bytea,p_manifest bytea,p_original bytea
) RETURNS TABLE(resource_id uuid,event_sequence bigint,replay boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $finance$
DECLARE d jsonb; e jsonb; k text; rid uuid; digest text; old auditproof.finance_commands%ROWTYPE;
 src auditproof.finance_sources%ROWTYPE; r jsonb; inv uuid; pay uuid; seq bigint; head text; ver bigint; proposal uuid;
BEGIN
 IF p_tenant IS NULL OR p_sequence IS NULL OR p_event_id IS NULL OR p_actor IS NULL OR p_action IS NULL OR p_resource IS NULL OR p_occurred_at IS NULL OR p_data IS NULL OR p_event_hash IS NULL OR p_expected_previous_hash IS NULL OR p_manifest IS NULL OR p_original IS NULL OR p_request_id IS NULL OR octet_length(p_request_id) NOT BETWEEN 1 AND 128 OR p_request_id ~ '[\x01-\x1f\x7f]' OR btrim(p_request_id)='' OR p_request_digest IS NULL OR octet_length(p_request_digest)<>32 OR octet_length(p_manifest)>2097152 THEN
  RAISE EXCEPTION 'invalid finance input' USING ERRCODE='AP004'; END IF;
 IF NOT auditproof.finance_document_valid(p_manifest) THEN RAISE EXCEPTION 'invalid finance manifest structure' USING ERRCODE='AP004'; END IF;
 d:=convert_from(p_manifest,'UTF8')::jsonb; e:=p_data::jsonb; digest:=encode(sha256(p_manifest),'hex');
 k:=CASE d->>'format' WHEN 'auditproof-finance-source-v1' THEN 'source' WHEN 'auditproof-finance-run-v1' THEN 'run' WHEN 'auditproof-finance-review-v1' THEN 'review' ELSE '' END;
 rid:=(d->>'id')::uuid;
 IF k='' OR d->>'tenant_id' IS DISTINCT FROM p_tenant OR d->>'principal_id' IS DISTINCT FROM p_actor OR d->>'id' IS DISTINCT FROM p_resource OR p_action IS DISTINCT FROM 'finance.'||k||'.accepted'
 OR p_event_id IS DISTINCT FROM 'finance:'||k||':'||encode(sha256(convert_to(p_request_id,'UTF8')),'hex')
 OR e IS DISTINCT FROM jsonb_build_object('finance_format','auditproof-finance-event-v1','kind',k,'id',d->>'id','principal_id',p_actor,'manifest_sha256',digest) THEN
  RAISE EXCEPTION 'finance event binding mismatch' USING ERRCODE='AP004'; END IF;
 IF p_request_digest IS DISTINCT FROM sha256(convert_to('auditproof-finance-request-v1','UTF8') || decode('00','hex') || convert_to(replace(convert_from(p_manifest,'UTF8'),'"id":"'||(d->>'id')||'"','"id":""'),'UTF8')) THEN
  RAISE EXCEPTION 'request digest mismatch' USING ERRCODE='AP004'; END IF;
 IF k='source' THEN
  IF octet_length(p_original)>1048576 OR d->>'original_sha256' IS DISTINCT FROM encode(sha256(p_original),'hex') OR jsonb_array_length(d->'rows') NOT BETWEEN 0 AND 1000 THEN RAISE EXCEPTION 'source binding mismatch' USING ERRCODE='AP004'; END IF;
 ELSIF octet_length(p_original)<>0 THEN RAISE EXCEPTION 'unexpected original bytes' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 SELECT * INTO old FROM auditproof.finance_commands WHERE tenant_id=p_tenant AND kind=k AND request_id=p_request_id;
 IF FOUND THEN
  IF old.request_digest<>p_request_digest OR old.kind<>k THEN RAISE EXCEPTION 'finance request conflict' USING ERRCODE='AP003'; END IF;
  RETURN QUERY SELECT coalesce(old.source_id,old.run_id,old.review_id),old.event_sequence,true; RETURN;
 END IF;
 IF k='source' THEN
  SELECT * INTO src FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND source_type=d->>'source_type' AND original_sha256=d->>'original_sha256' AND parser_version=d->>'parser_version';
  IF FOUND THEN
   IF (convert_from(src.manifest,'UTF8')::jsonb - 'id' - 'principal_id') IS DISTINCT FROM (d - 'id' - 'principal_id') THEN RAISE EXCEPTION 'source alias content conflict' USING ERRCODE='AP003'; END IF;
   INSERT INTO auditproof.finance_commands VALUES(p_tenant,p_request_id,p_request_digest,k,src.id,NULL,NULL,src.event_sequence);
   RETURN QUERY SELECT src.id,src.event_sequence,true; RETURN;
  END IF;
 ELSIF octet_length(p_original)<>0 THEN RAISE EXCEPTION 'unexpected original bytes' USING ERRCODE='AP004';
 END IF;
 IF k='run' THEN
  inv:=(d->>'invoice_source_id')::uuid; pay:=(d->>'payment_source_id')::uuid;
  IF NOT EXISTS(SELECT 1 FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND id=inv AND source_type='invoice' AND manifest_sha256=d->>'invoice_manifest_sha256') OR NOT EXISTS(SELECT 1 FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND id=pay AND source_type='payment' AND manifest_sha256=d->>'payment_manifest_sha256') THEN RAISE EXCEPTION 'selected source mismatch' USING ERRCODE='AP004'; END IF;
  IF jsonb_array_length(d->'rows')<>(SELECT count(*) FROM auditproof.finance_source_rows WHERE tenant_id=p_tenant AND source_id IN(inv,pay)) THEN RAISE EXCEPTION 'incomplete result provenance' USING ERRCODE='AP004'; END IF;
 ELSIF k='review' THEN
  inv:=(d->>'run_id')::uuid;
  IF NOT EXISTS(SELECT 1 FROM auditproof.finance_runs WHERE tenant_id=p_tenant AND id=inv) THEN RAISE EXCEPTION 'unknown run' USING ERRCODE='AP004'; END IF;
  SELECT manifest_sha256,version INTO head,ver FROM auditproof.finance_reviews WHERE tenant_id=p_tenant AND run_id=inv ORDER BY version DESC LIMIT 1;
  IF d->>'previous_sha256' IS DISTINCT FROM coalesce(head,'') THEN RAISE EXCEPTION 'review head conflict' USING ERRCODE='AP003'; END IF;
  proposal:=nullif(d->>'proposal_id','')::uuid;
  IF proposal IS NOT NULL AND NOT EXISTS(SELECT 1 FROM auditproof.finance_reviews WHERE tenant_id=p_tenant AND run_id=inv AND id=proposal AND kind='proposal' AND source_type=d->>'source_type' AND ordinal=(d->>'ordinal')::int) THEN RAISE EXCEPTION 'invalid proposal reference' USING ERRCODE='AP004'; END IF;
  IF (d->>'ordinal')::int>0 AND NOT EXISTS(SELECT 1 FROM auditproof.finance_results WHERE tenant_id=p_tenant AND run_id=inv AND source_type=d->>'source_type' AND ordinal=(d->>'ordinal')::int) THEN RAISE EXCEPTION 'invalid review row' USING ERRCODE='AP004'; END IF;
 END IF;
 PERFORM auditproof.append_event_v1(p_tenant,p_sequence,p_event_id,p_actor,p_action,p_resource,p_occurred_at,p_data,p_event_hash,p_expected_previous_hash);
 INSERT INTO auditproof.finance_workspaces VALUES(p_tenant) ON CONFLICT DO NOTHING;
 IF k='source' THEN
  INSERT INTO auditproof.finance_sources VALUES(p_tenant,rid,d->>'source_type',d->>'parser_version',d->>'original_sha256',p_original,p_manifest,digest,p_sequence);
  FOR r IN SELECT value FROM jsonb_array_elements(d->'rows') LOOP
   INSERT INTO auditproof.finance_source_rows VALUES(p_tenant,rid,d->>'source_type',(r->>'ordinal')::int,r);
  END LOOP;
 ELSIF k='run' THEN
  INSERT INTO auditproof.finance_runs(tenant_id,id,invoice_source_id,payment_source_id,manifest,manifest_sha256,event_sequence) VALUES(p_tenant,rid,inv,pay,p_manifest,digest,p_sequence);
  FOR r IN SELECT value FROM jsonb_array_elements(d->'rows') LOOP
   INSERT INTO auditproof.finance_results VALUES(p_tenant,rid,CASE r->>'source_type' WHEN 'invoice' THEN inv WHEN 'payment' THEN pay END,r->>'source_type',(r->>'ordinal')::int,r);
  END LOOP;
 ELSE
  INSERT INTO auditproof.finance_reviews VALUES(p_tenant,rid,inv,coalesce(ver,0)+1,d->>'previous_sha256',p_manifest,digest,d->>'kind',proposal,d->>'source_type',(d->>'ordinal')::int,p_sequence);
 END IF;
 INSERT INTO auditproof.finance_commands VALUES(p_tenant,p_request_id,p_request_digest,k,CASE WHEN k='source' THEN rid END,CASE WHEN k='run' THEN rid END,CASE WHEN k='review' THEN rid END,p_sequence);
 RETURN QUERY SELECT rid,p_sequence,false;
EXCEPTION WHEN data_exception OR check_violation OR foreign_key_violation OR not_null_violation THEN
 RAISE EXCEPTION 'invalid finance relationship or payload' USING ERRCODE='AP004';
WHEN unique_violation THEN RAISE EXCEPTION 'finance identity conflict' USING ERRCODE='AP003';
END $finance$;
ALTER FUNCTION auditproof.accept_finance_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea,bytea) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.accept_finance_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea,bytea) FROM PUBLIC,auditproof_app,auditproof_reader;
GRANT EXECUTE ON FUNCTION auditproof.accept_finance_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea,bytea) TO auditproof_app;
