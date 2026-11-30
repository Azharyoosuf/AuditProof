.PHONY: test check build frontend-test integration

test:
	go test -race -count=1 ./...

frontend-test:
	node --test web/helpers_test.mjs

check:
	test -z "$$(gofmt -l $$(go list -f '{{.Dir}}' ./...))"
	go vet ./...
	go mod verify

build:
	go build -trimpath -o bin/auditproof ./cmd/auditproof

integration:
	test -n "$$AUDITPROOF_TEST_DATABASE_URL"
	go test -race -count=1 -v ./internal/ledger
