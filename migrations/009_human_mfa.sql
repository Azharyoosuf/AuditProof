-- Operational authentication state; never independently anchored business evidence.
DO $roles$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles r WHERE r.rolname='auditproof_mfa_admin' AND (
  r.rolcanlogin OR r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls
  OR EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member=r.oid)
  OR EXISTS(SELECT 1 FROM pg_catalog.pg_roles denied WHERE denied.rolname IN ('auditproof_app','auditproof_reader','auditproof_publisher','auditproof_owner') AND pg_catalog.pg_has_role(denied.oid,r.oid,'MEMBER'))
 )) THEN RAISE EXCEPTION 'unsafe existing MFA admin role; review privileges separately'; END IF;
 IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='auditproof_mfa_admin') THEN
  CREATE ROLE auditproof_mfa_admin NOLOGIN;
 END IF;
END $roles$;
CREATE SCHEMA auditproof_auth AUTHORIZATION auditproof_owner;
REVOKE ALL ON SCHEMA auditproof_auth FROM PUBLIC;
GRANT USAGE ON SCHEMA auditproof_auth TO auditproof_app,auditproof_mfa_admin;
CREATE TABLE auditproof_auth.realm (singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), value jsonb NOT NULL);
CREATE TABLE auditproof_auth.principals (
 tenant text NOT NULL CHECK(length(tenant) BETWEEN 1 AND 128),
 principal text NOT NULL CHECK(length(principal) BETWEEN 1 AND 128),
 handle bytea NOT NULL UNIQUE CHECK(octet_length(handle)=32), epoch bigint NOT NULL DEFAULT 1 CHECK(epoch>0),
 window_at timestamptz NOT NULL DEFAULT clock_timestamp(), begins integer NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant,principal));
CREATE TABLE auditproof_auth.credentials (
 id text PRIMARY KEY CHECK(length(id) BETWEEN 1 AND 2048), tenant text NOT NULL, principal text NOT NULL,
 ciphertext bytea NOT NULL CHECK(octet_length(ciphertext) BETWEEN 1 AND 65536),
 sign_count bigint NOT NULL CHECK(sign_count BETWEEN 0 AND 4294967295), revoked boolean NOT NULL DEFAULT false,
 FOREIGN KEY(tenant,principal) REFERENCES auditproof_auth.principals);
CREATE TABLE auditproof_auth.grants (
 hash text PRIMARY KEY CHECK(hash ~ '^[0-9a-f]{64}$'), tenant text NOT NULL, principal text NOT NULL,
 epoch bigint NOT NULL, reference text NOT NULL CHECK(length(reference) BETWEEN 1 AND 1024),
 expires_at timestamptz NOT NULL, reserved boolean NOT NULL DEFAULT false,
 FOREIGN KEY(tenant,principal) REFERENCES auditproof_auth.principals);
CREATE TABLE auditproof_auth.challenges (
 hash text PRIMARY KEY CHECK(hash ~ '^[0-9a-f]{64}$'), tenant text NOT NULL, principal text NOT NULL,
 value jsonb NOT NULL CHECK(octet_length(value::text)<=65536), grant_hash text,
 expires_at timestamptz NOT NULL, consumed boolean NOT NULL DEFAULT false,
 FOREIGN KEY(tenant,principal) REFERENCES auditproof_auth.principals);
CREATE TABLE auditproof_auth.security_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, happened_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 tenant text NOT NULL, principal text NOT NULL, outcome text NOT NULL CHECK(outcome IN ('accepted','denied','grant','recovery')));
-- Explicit capacity denial, never an automatic purge of retained outcomes.
CREATE FUNCTION auditproof_auth.record_event(t text,p text,o text) RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN
 IF (SELECT count(*) FROM auditproof_auth.security_events)>=100000 THEN RAISE EXCEPTION 'MFA capacity' USING ERRCODE='54000'; END IF;
 INSERT INTO auditproof_auth.security_events(tenant,principal,outcome) VALUES(t,p,o);
END $$;
CREATE FUNCTION auditproof_auth.user_value(t text,p text,token text) RETURNS jsonb LANGUAGE sql SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('subject',jsonb_build_object('tenant_id',t,'principal_id',p,'token_hash',token),'handle',encode(u.handle,'base64'),'epoch',u.epoch,'credentials',coalesce((SELECT jsonb_agg(jsonb_build_object('id',c.id,'ciphertext',encode(c.ciphertext,'base64'),'sign_count',c.sign_count) ORDER BY c.id) FROM auditproof_auth.credentials c WHERE c.tenant=t AND c.principal=p AND NOT c.revoked),'[]'::jsonb)) FROM auditproof_auth.principals u WHERE u.tenant=t AND u.principal=p
$$;
CREATE FUNCTION auditproof_auth.admin(op text,a jsonb) RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE t text:=a->'subject'->>'tenant_id'; p text:=a->'subject'->>'principal_id'; e bigint;
BEGIN
 IF a IS NULL OR jsonb_typeof(a)<>'object' OR octet_length(a::text)>65536 THEN RAISE EXCEPTION 'invalid MFA input'; END IF;
 PERFORM pg_advisory_xact_lock(470124901);
 IF op='initialize' THEN
  IF jsonb_typeof(a->'rp_id') IS DISTINCT FROM 'string' OR jsonb_typeof(a->'origin') IS DISTINCT FROM 'string' OR jsonb_typeof(a->'key_hash') IS DISTINCT FROM 'string' OR length(a->>'rp_id') NOT BETWEEN 1 AND 253 OR length(a->>'origin') NOT BETWEEN 1 AND 2048 OR (a->>'key_hash') !~ '^[0-9a-f]{64}$' OR NOT(a ?& ARRAY['rp_id','origin','key_hash']) THEN RAISE EXCEPTION 'invalid realm'; END IF;
  IF EXISTS(SELECT 1 FROM auditproof_auth.realm WHERE value<>a) THEN RAISE EXCEPTION 'realm mismatch'; END IF;
  INSERT INTO auditproof_auth.realm(value) VALUES(a) ON CONFLICT DO NOTHING;
  RETURN '{}'::jsonb;
 END IF;
 IF op NOT IN ('grant','recovery') OR NOT EXISTS(SELECT 1 FROM auditproof_auth.realm) THEN RAISE EXCEPTION 'invalid MFA operation'; END IF;
 IF t IS NULL OR p IS NULL OR (a->>'grant_hash') IS NULL OR (a->>'reference') IS NULL OR (a->>'handle') IS NULL THEN RAISE EXCEPTION 'invalid grant'; END IF;
 INSERT INTO auditproof_auth.principals(tenant,principal,handle) VALUES(t,p,decode(a->>'handle','base64')) ON CONFLICT(tenant,principal) DO NOTHING;
 SELECT epoch INTO e FROM auditproof_auth.principals WHERE tenant=t AND principal=p FOR UPDATE;
 PERFORM 1 FROM auditproof_auth.credentials WHERE tenant=t AND principal=p ORDER BY id FOR UPDATE;
 IF op='recovery' THEN
  UPDATE auditproof_auth.credentials SET revoked=true WHERE tenant=t AND principal=p;
  UPDATE auditproof_auth.principals SET epoch=epoch+1 WHERE tenant=t AND principal=p RETURNING epoch INTO e;
 END IF;
 DELETE FROM auditproof_auth.challenges WHERE tenant=t AND principal=p;
 DELETE FROM auditproof_auth.grants WHERE tenant=t AND principal=p;
 INSERT INTO auditproof_auth.grants(hash,tenant,principal,epoch,reference,expires_at) VALUES(a->>'grant_hash',t,p,e,a->>'reference',clock_timestamp()+interval '15 minutes');
 PERFORM auditproof_auth.record_event(t,p,op);
 RETURN auditproof_auth.user_value(t,p,a->'subject'->>'token_hash');
END $$;
CREATE FUNCTION auditproof_auth.runtime(op text,a jsonb) RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE t text:=a->'subject'->>'tenant_id'; p text:=a->'subject'->>'principal_id';
 u auditproof_auth.principals; c auditproof_auth.challenges; g auditproof_auth.grants; r auditproof_auth.credentials;
 v jsonb; n timestamptz:=clock_timestamp();
BEGIN
 IF a IS NULL OR jsonb_typeof(a)<>'object' OR octet_length(a::text)>100000 THEN RAISE EXCEPTION 'invalid MFA input'; END IF;
 IF op='realm' THEN RETURN (SELECT value FROM auditproof_auth.realm); END IF;
 IF op IN ('load','lock','finish','deny') THEN
  SELECT * INTO c FROM auditproof_auth.challenges WHERE hash=a->>'id_hash';
  IF NOT FOUND THEN RETURN NULL; END IF;
  t:=c.tenant; p:=c.principal;
 END IF;
 -- This admission lock also bounds global challenge/event capacity across replicas.
 IF op IN ('begin','lock','finish','deny') THEN PERFORM pg_advisory_xact_lock(470124901); END IF;
 SELECT * INTO u FROM auditproof_auth.principals WHERE tenant=t AND principal=p FOR UPDATE;
 IF NOT FOUND THEN RETURN NULL; END IF;
 PERFORM 1 FROM auditproof_auth.credentials WHERE tenant=t AND principal=p ORDER BY id FOR UPDATE;
 n:=clock_timestamp();
 IF op='user' THEN RETURN auditproof_auth.user_value(t,p,a->'subject'->>'token_hash'); END IF;
 IF op='binding' THEN
  RETURN to_jsonb(u.epoch=(a->>'epoch')::bigint AND EXISTS(SELECT 1 FROM auditproof_auth.credentials WHERE tenant=t AND principal=p AND id=a->>'credential_id' AND NOT revoked));
 END IF;
 IF op='begin' THEN
  -- Reclaim only expired operational rows, in a bounded batch.
  DELETE FROM auditproof_auth.challenges WHERE hash IN (SELECT hash FROM auditproof_auth.challenges WHERE expires_at<n ORDER BY expires_at LIMIT 100);
  DELETE FROM auditproof_auth.grants WHERE hash IN (SELECT hash FROM auditproof_auth.grants WHERE expires_at<n ORDER BY expires_at LIMIT 100);
  IF u.window_at<n-interval '1 minute' THEN u.begins:=0; u.window_at:=n; END IF;
  IF u.begins>=10 OR (SELECT count(*) FROM auditproof_auth.challenges WHERE tenant=t AND principal=p AND NOT consumed)>=3 OR (SELECT count(*) FROM auditproof_auth.challenges)>=1000 THEN RAISE EXCEPTION 'MFA capacity' USING ERRCODE='54000'; END IF;
  UPDATE auditproof_auth.principals SET begins=u.begins+1,window_at=u.window_at WHERE tenant=t AND principal=p;
  v:=a->'ceremony';
  IF v->'subject' IS DISTINCT FROM a->'subject' OR jsonb_typeof(v->'session_data') IS DISTINCT FROM 'object' OR (v->>'cookie_hash') IS NULL OR (v->>'csrf_hash') IS NULL OR (v->>'epoch') IS NULL OR v->>'kind' NOT IN ('login','registration') OR (v->>'epoch')::bigint<>u.epoch OR v->>'cookie_hash' !~ '^[0-9a-f]{64}$' OR v->>'csrf_hash' !~ '^[0-9a-f]{64}$' OR NOT(v ?& ARRAY['kind','epoch','cookie_hash','csrf_hash','session_data']) THEN RAISE EXCEPTION 'invalid ceremony'; END IF;
  IF v->>'kind'='registration' THEN
   SELECT * INTO g FROM auditproof_auth.grants WHERE hash=a->>'grant_hash' AND tenant=t AND principal=p FOR UPDATE;
   IF NOT FOUND OR g.reserved OR g.expires_at<=clock_timestamp() OR g.epoch<>u.epoch THEN RETURN NULL; END IF;
   UPDATE auditproof_auth.grants SET reserved=true WHERE hash=g.hash;
  ELSIF NOT EXISTS(SELECT 1 FROM auditproof_auth.credentials WHERE tenant=t AND principal=p AND NOT revoked) THEN RETURN NULL;
  END IF;
  v:=jsonb_set(v,ARRAY['expires_at'],to_jsonb(n+interval '5 minutes'));
  INSERT INTO auditproof_auth.challenges(hash,tenant,principal,value,grant_hash,expires_at) VALUES(v->>'id_hash',t,p,v,g.hash,n+interval '5 minutes');
  RETURN '{}'::jsonb;
 END IF;
 IF op IN ('load','lock','finish','deny') THEN
  SELECT * INTO c FROM auditproof_auth.challenges WHERE hash=a->>'id_hash' FOR UPDATE;
  n:=clock_timestamp();
  IF c.consumed OR c.expires_at<=n OR (c.value->>'epoch')::bigint<>u.epoch THEN RETURN NULL; END IF;
  IF op='load' THEN RETURN c.value; END IF;
  IF op='lock' THEN RETURN jsonb_build_object('user',auditproof_auth.user_value(t,p,c.value->'subject'->>'token_hash'),'ceremony',c.value); END IF;
  UPDATE auditproof_auth.challenges SET consumed=true WHERE hash=c.hash;
  IF op='deny' OR a->>'cookie_hash' IS DISTINCT FROM c.value->>'cookie_hash' OR a->>'csrf_hash' IS DISTINCT FROM c.value->>'csrf_hash' THEN
   PERFORM auditproof_auth.record_event(t,p,'denied'); RETURN NULL;
  END IF;
  IF c.value->>'kind'='registration' THEN
   SELECT * INTO g FROM auditproof_auth.grants WHERE hash=c.grant_hash FOR UPDATE;
   IF NOT FOUND OR NOT g.reserved OR g.expires_at<=clock_timestamp() OR g.epoch<>u.epoch OR (SELECT count(*) FROM auditproof_auth.credentials WHERE tenant=t AND principal=p AND NOT revoked)>=8 OR EXISTS(SELECT 1 FROM auditproof_auth.credentials WHERE id=a->'credential'->>'id') THEN
    PERFORM auditproof_auth.record_event(t,p,'denied'); RETURN NULL;
   END IF;
   INSERT INTO auditproof_auth.credentials(id,tenant,principal,ciphertext,sign_count) VALUES(a->'credential'->>'id',t,p,decode(a->'credential'->>'ciphertext','base64'),(a->'credential'->>'sign_count')::bigint);
   UPDATE auditproof_auth.principals SET epoch=epoch+1 WHERE tenant=t AND principal=p RETURNING epoch INTO u.epoch;
   DELETE FROM auditproof_auth.grants WHERE tenant=t AND principal=p;
  ELSE
   SELECT * INTO r FROM auditproof_auth.credentials WHERE tenant=t AND principal=p AND id=a->'credential'->>'id' AND NOT revoked;
   IF NOT FOUND OR ((r.sign_count>0 OR (a->'credential'->>'sign_count')::bigint>0) AND (a->'credential'->>'sign_count')::bigint<=r.sign_count) THEN
    PERFORM auditproof_auth.record_event(t,p,'denied'); RETURN NULL;
   END IF;
   UPDATE auditproof_auth.credentials SET ciphertext=decode(a->'credential'->>'ciphertext','base64'),sign_count=(a->'credential'->>'sign_count')::bigint WHERE id=r.id;
  END IF;
  PERFORM auditproof_auth.record_event(t,p,'accepted');
  RETURN jsonb_build_object('credential_id',a->'credential'->>'id','epoch',u.epoch);
 END IF;
 RAISE EXCEPTION 'invalid MFA operation';
END $$;
DO $ownership$ DECLARE obj record; BEGIN
 FOR obj IN SELECT tablename FROM pg_catalog.pg_tables WHERE schemaname='auditproof_auth' LOOP
  EXECUTE format('ALTER TABLE auditproof_auth.%I OWNER TO auditproof_owner',obj.tablename);
 END LOOP;
END $ownership$;
ALTER FUNCTION auditproof_auth.record_event(text,text,text) OWNER TO auditproof_owner;
ALTER FUNCTION auditproof_auth.user_value(text,text,text) OWNER TO auditproof_owner;
ALTER FUNCTION auditproof_auth.admin(text,jsonb) OWNER TO auditproof_owner;
ALTER FUNCTION auditproof_auth.runtime(text,jsonb) OWNER TO auditproof_owner;
REVOKE ALL ON ALL TABLES IN SCHEMA auditproof_auth FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher,auditproof_mfa_admin;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA auditproof_auth FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher,auditproof_mfa_admin;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA auditproof_auth FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher,auditproof_mfa_admin;
GRANT EXECUTE ON FUNCTION auditproof_auth.runtime(text,jsonb) TO auditproof_app;
GRANT EXECUTE ON FUNCTION auditproof_auth.admin(text,jsonb) TO auditproof_mfa_admin;
