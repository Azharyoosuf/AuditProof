// Package migrations applies checksummed PostgreSQL migrations with admin credentials.
package migrations

import _ "embed"

// SQL is the legacy migration 001 export, retained for explicit legacy fixtures.
// Do not replay it against an upgraded schema: it restores direct event INSERT.
// Supported setup and upgrades must use Apply with separate admin credentials.
//
//go:embed 001_audit_log.sql
var SQL string

//go:embed 002_publication_append.sql
var publicationSQL string

//go:embed 003_finance.sql
var financeSQL string

//go:embed 004_publication_worker.sql
var publicationWorkerSQL string

//go:embed 005_import_staging.sql
var importStagingSQL string

//go:embed 006_finance_approval.sql
var financeApprovalSQL string

//go:embed 007_report_schedules.sql
var reportSchedulesSQL string

//go:embed 008_report_snapshots.sql
var reportSnapshotsSQL string

//go:embed 009_human_mfa.sql
var humanMFASQL string
