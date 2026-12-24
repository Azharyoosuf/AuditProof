.PHONY: test check build frontend-test integration compatibility-test tooling-test finish-check signer-build vault-build vault-template-test publisher-build

test:
	go test -p 1 -race -count=1 ./...

frontend-test:
	node --test web/helpers_test.mjs web/app_test.mjs web/finance_test.mjs web/reports_test.mjs web/mfa_test.mjs

check:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/check_go_format.py
	go vet ./...
	go mod verify

build:
	go build -trimpath -o bin/auditproof ./cmd/auditproof

integration:
	test -n "$$AUDITPROOF_TEST_DATABASE_URL"
	go test -race -count=1 -v ./internal/ledger

compatibility-test:
	test -n "$$AUDITPROOF_TEST_DATABASE_URL"
	go test -p 1 -race -count=1 -v -run '^Test(ComponentInteractionPipeline|FinancialInteractionStoragePublication|ImportHTTPPostgresAcceptancePublication|ReconciliationHTTPPostgresReviewApproval|FinancialExportHTTPPostgresOfflineCLI|FinancialAcceptanceLiteralWorkflow|ReportScheduleHTTPPersistenceAndAuthority|ReportSnapshotsHTTPAndOfflineCLI|AccessPolicyRealPostgres|PublicationPostgresPipeline)$$' ./internal/integration
	go test -p 1 -race -count=1 ./internal/vault
	$(MAKE) frontend-test

tooling-test:
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_linux_service_exit.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_govulncheck_report.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/test_signer_build_context.py
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_codex_finish_check.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_reliability_recovery.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_backup_restore.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_fresh_cluster_restore.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_physical_recovery.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_storage_failure.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_performance_calibration.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_performance_increment.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_release_candidates.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_go_format.py -v
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p 'test_calibration_*.py' -v

finish-check:
	python3 scripts/codex_finish_check.py --check

signer-build:
	go build -trimpath -o bin/auditproof-signer ./cmd/auditproof-signer

vault-build:
	go build -trimpath -o bin/auditproof-vault ./cmd/auditproof-vault

vault-template-test:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/test_vault_template.py

publisher-build:
	go build -trimpath -o bin/auditproof-publisher ./cmd/auditproof-publisher
