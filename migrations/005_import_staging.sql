-- Draft retry keys expire with the 24-hour draft. Finalized tombstones and all
-- accepted finance originals remain permanent; cleanup touches drafts only.
CREATE TABLE auditproof.import_stages (
 tenant_id text NOT NULL CHECK(auditproof.finance_text(tenant_id,128)),
 id uuid NOT NULL, principal_id text NOT NULL CHECK(auditproof.finance_text(principal_id,128)),
 request_id text NOT NULL CHECK(auditproof.finance_text(request_id,128)),
 source_type text NOT NULL CHECK(source_type IN ('invoice','payment')),
 filename text NOT NULL CHECK(octet_length(filename)<=255 AND filename !~ '[[:cntrl:]]'),
 parser_version text NOT NULL CHECK(parser_version='csv-v1'),
 original_sha256 text NOT NULL CHECK(original_sha256 ~ '^[0-9a-f]{64}$'),
 manifest_sha256 text NOT NULL CHECK(manifest_sha256='' OR manifest_sha256 ~ '^[0-9a-f]{64}$'),
 original bytea CHECK(octet_length(original)<=1048576),
 created_at timestamptz NOT NULL, expires_at timestamptz NOT NULL,
 finalized_source_id uuid, finalize_request_id text,
 PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,principal_id,request_id),
 FOREIGN KEY(tenant_id,finalized_source_id) REFERENCES auditproof.finance_sources(tenant_id,id),
 CHECK(expires_at=created_at+interval '24 hours'),
 CHECK((finalized_source_id IS NULL AND finalize_request_id IS NULL AND original IS NOT NULL)
 OR (finalized_source_id IS NOT NULL AND finalize_request_id IS NOT NULL AND original IS NULL)),
 CHECK(original IS NULL OR encode(sha256(original),'hex')=original_sha256)
);
ALTER TABLE auditproof.import_stages OWNER TO auditproof_owner;
REVOKE ALL ON auditproof.import_stages FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT SELECT ON auditproof.import_stages TO auditproof_app;

-- The lock order is tenant, global import admission, stage row, publication.
-- Global cleanup only removes expired drafts and never locks another tenant.
CREATE FUNCTION auditproof.stage_import_v1(p_tenant text,p_principal text,p_request text,p_kind text,p_filename text,p_original bytea,p_id uuid,p_template bytea)
RETURNS TABLE(stage_id uuid,replay boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $stage$
DECLARE old auditproof.import_stages%ROWTYPE; sid uuid; stamp timestamptz; candidate bytea; d jsonb;
BEGIN
 IF NOT auditproof.finance_text(p_tenant,128) OR NOT auditproof.finance_text(p_principal,128)
 OR NOT auditproof.finance_text(p_request,128) OR p_kind IS NULL OR p_kind NOT IN ('invoice','payment')
 OR p_filename IS NULL OR octet_length(p_filename)>255 OR p_filename ~ '[[:cntrl:]]'
 OR p_original IS NULL OR octet_length(p_original)>1048576 OR p_template IS NULL THEN
 RAISE EXCEPTION 'invalid import input' USING ERRCODE='AP004'; END IF;
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 PERFORM pg_advisory_xact_lock(4707761634006376453::bigint);
 stamp:=clock_timestamp();
 DELETE FROM auditproof.import_stages WHERE finalized_source_id IS NULL AND expires_at<=stamp;
 SELECT * INTO old FROM auditproof.import_stages WHERE tenant_id=p_tenant AND principal_id=p_principal AND request_id=p_request FOR UPDATE;
 IF FOUND THEN
  IF old.source_type<>p_kind OR old.original_sha256<>encode(sha256(p_original),'hex') OR old.parser_version<>'csv-v1' THEN
   RAISE EXCEPTION 'import request conflict' USING ERRCODE='AP003'; END IF;
  RETURN QUERY SELECT old.id,true; RETURN;
 END IF;
 IF (SELECT count(*) FROM auditproof.import_stages WHERE tenant_id=p_tenant AND finalized_source_id IS NULL)>=10
 OR (SELECT coalesce(sum(octet_length(original)),0) FROM auditproof.import_stages WHERE tenant_id=p_tenant AND finalized_source_id IS NULL)+octet_length(p_original)>10485760
 OR (SELECT count(*) FROM auditproof.import_stages WHERE finalized_source_id IS NULL)>=100
 OR (SELECT coalesce(sum(octet_length(original)),0) FROM auditproof.import_stages WHERE finalized_source_id IS NULL)+octet_length(p_original)>104857600 THEN
  RAISE EXCEPTION 'import quota exceeded' USING ERRCODE='AP105'; END IF;
 sid:=p_id;
 IF sid IS NULL OR uuid_extract_version(sid) IS DISTINCT FROM 7 THEN RAISE EXCEPTION 'invalid import ID' USING ERRCODE='AP004'; END IF;
 IF octet_length(p_template)>0 THEN
  IF NOT auditproof.finance_document_valid(p_template) THEN RAISE EXCEPTION 'invalid import candidate' USING ERRCODE='AP004'; END IF;
  d:=convert_from(p_template,'UTF8')::jsonb;
  IF d->>'format'<>'auditproof-finance-source-v1' OR d->>'tenant_id'<>p_tenant OR d->>'principal_id'<>p_principal
  OR d->>'source_type'<>p_kind OR d->>'id'<>sid::text OR d->>'original_sha256'<>encode(sha256(p_original),'hex') THEN
   RAISE EXCEPTION 'import candidate binding mismatch' USING ERRCODE='AP004'; END IF;
  candidate:=p_template;
 END IF;
 INSERT INTO auditproof.import_stages VALUES(p_tenant,sid,p_principal,p_request,p_kind,p_filename,'csv-v1',encode(sha256(p_original),'hex'),CASE WHEN candidate IS NULL THEN '' ELSE encode(sha256(candidate),'hex') END,p_original,stamp,stamp+interval '24 hours',NULL,NULL);
 RETURN QUERY SELECT sid,false;
END $stage$;

-- App cannot SELECT FOR UPDATE without UPDATE grants. This narrow lock function
-- acquires the owned row before acceptance enters publication admission.
CREATE FUNCTION auditproof.lock_import_v1(p_tenant text,p_principal text,p_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $lock$
DECLARE st auditproof.import_stages%ROWTYPE;
BEGIN
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 PERFORM pg_advisory_xact_lock(4707761634006376453::bigint);
 SELECT * INTO st FROM auditproof.import_stages WHERE tenant_id=p_tenant AND principal_id=p_principal AND id::text=p_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown import' USING ERRCODE='AP101'; END IF;
 IF st.finalized_source_id IS NULL AND st.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'expired import' USING ERRCODE='AP102'; END IF;
END $lock$;
ALTER FUNCTION auditproof.lock_import_v1(text,text,text) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.lock_import_v1(text,text,text) FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT EXECUTE ON FUNCTION auditproof.lock_import_v1(text,text,text) TO auditproof_app;

CREATE FUNCTION auditproof.finish_import_v1(p_tenant text,p_principal text,p_id uuid,p_request text,p_source uuid,p_expected text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $finish$
DECLARE st auditproof.import_stages%ROWTYPE; src auditproof.finance_sources%ROWTYPE;
BEGIN
 PERFORM pg_advisory_xact_lock(auditproof.tenant_lock_key(p_tenant));
 PERFORM pg_advisory_xact_lock(4707761634006376453::bigint);
 SELECT * INTO st FROM auditproof.import_stages WHERE tenant_id=p_tenant AND id=p_id AND principal_id=p_principal FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown import' USING ERRCODE='AP101'; END IF;
 IF st.finalized_source_id IS NOT NULL THEN
  IF st.finalized_source_id<>p_source OR st.manifest_sha256<>p_expected THEN RAISE EXCEPTION 'import binding conflict' USING ERRCODE='AP003'; END IF;
  RETURN;
 END IF;
 IF st.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'expired import' USING ERRCODE='AP102'; END IF;
 IF st.manifest_sha256='' THEN RAISE EXCEPTION 'invalid import' USING ERRCODE='AP103'; END IF;
 IF st.manifest_sha256 IS DISTINCT FROM p_expected OR NOT auditproof.finance_text(p_request,128) THEN RAISE EXCEPTION 'import binding conflict' USING ERRCODE='AP003'; END IF;
 SELECT * INTO src FROM auditproof.finance_sources WHERE tenant_id=p_tenant AND id=p_source;
 IF NOT FOUND OR src.original IS DISTINCT FROM st.original OR src.source_type<>st.source_type OR src.parser_version<>st.parser_version THEN
 RAISE EXCEPTION 'import source mismatch' USING ERRCODE='AP001'; END IF;
 UPDATE auditproof.import_stages SET finalized_source_id=p_source,finalize_request_id=p_request,original=NULL WHERE tenant_id=p_tenant AND id=p_id;
END $finish$;
ALTER FUNCTION auditproof.stage_import_v1(text,text,text,text,text,bytea,uuid,bytea) OWNER TO auditproof_owner;
ALTER FUNCTION auditproof.finish_import_v1(text,text,uuid,text,uuid,text) OWNER TO auditproof_owner;
REVOKE ALL ON FUNCTION auditproof.stage_import_v1(text,text,text,text,text,bytea,uuid,bytea),auditproof.finish_import_v1(text,text,uuid,text,uuid,text) FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher;
GRANT EXECUTE ON FUNCTION auditproof.stage_import_v1(text,text,text,text,text,bytea,uuid,bytea),auditproof.finish_import_v1(text,text,uuid,text,uuid,text) TO auditproof_app;
