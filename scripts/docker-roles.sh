#!/bin/sh
# Sourced by the official PostgreSQL entrypoint on a NEW development volume.
# psql variable literals safely quote generated passwords; never echo them.
set -eu
psql --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" --set=ON_ERROR_STOP=1 \
  --set=app_password="$AUDITPROOF_APP_PASSWORD" --set=reader_password="$AUDITPROOF_READER_PASSWORD" <<'SQL'
CREATE ROLE auditproof_service LOGIN PASSWORD :'app_password' INHERIT;
GRANT auditproof_app TO auditproof_service;
CREATE ROLE auditproof_signer LOGIN PASSWORD :'reader_password' INHERIT;
GRANT auditproof_reader TO auditproof_signer;
SQL
