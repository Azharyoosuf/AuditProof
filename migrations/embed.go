// Package migrations exposes the initial PostgreSQL migration for the admin CLI.
package migrations

import _ "embed"

// SQL must be executed with migration-administrator credentials. The application
// must subsequently use a separate restricted login, never the schema owner.
//
//go:embed 001_audit_log.sql
var SQL string
