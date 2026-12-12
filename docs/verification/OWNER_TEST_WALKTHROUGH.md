# Owner repeatable user checks through Phase 5.2

2026-12-11. This guide follows the real audit console that exists now. Financial upload/reconciliation/exception/report screens are intentionally later5.3/5.4 work; their backend is tested through real HTTP/CLI rather than invented controls. [Actual agent-driven results](../evidence/reviews/2026-12-11-system/README.md), [coverage matrix](SYSTEM_REVIEW_COVERAGE.md).

## Safe setup

Use only an explicitly approved disposable PostgreSQL18 database. The integration fixture creates/drops isolated databases and login roles and uses synthetic local signing/custody; never point AUDITPROOF_TEST_DATABASE_URL at a customer/shared database. Starting containers/services or failure tests needs its own authorization. The review's fixture was removed; its approval does not start another one. No AWS account is required for these local checks.

With installed project Go/Node/Chrome and a disposable test database URL supplied privately in the environment, you can open the asserted browser fixture:

```sh
test -n "$AUDITPROOF_TEST_DATABASE_URL"
mkdir -p .local
AUDITPROOF_OWNER_BROWSER_DIR=$(mktemp -d "$PWD/.local/owner-browser.XXXXXX")
export AUDITPROOF_OWNER_BROWSER_DIR
printf '%s\n' "$AUDITPROOF_OWNER_BROWSER_DIR"
AUDITPROOF_SYSTEM_BROWSER_DIR="$AUDITPROOF_OWNER_BROWSER_DIR" go test -p 1 -race -count=1 -run '^TestSystemUserBrowser$' -v ./internal/integration
```

Leave that terminal running. Read ready.json in the printed private directory and open its localhost URL. The fixture waits at most10minutes. It is an asserted journey, not a general demo instance: adding extra successful events beyond the two below intentionally fails the103-record oracle. Synthetic credentials are `system-review-writer` and `system-review-reader`; never substitute real customer credentials. This fixture's in-process signer/test storage does not demonstrate production key separation or independent custody.

## Visible user journey

| Step | Action | Expected outcome |
| --- | --- | --- |
| 1 | Enter a wrong credential, then the synthetic writer credential | Clear error first; successful login shows101events/101covered and no token in local/session storage |
| 2 | Open Event ledger; load the next page |100initial rows, then101; filtering clearly applies only to loaded rows |
| 3 | Search for a nonexistent event, then clear filter | Explicit empty state; existing rows return |
| 4 | Open Append event. Set actor `person:reviewer`, action `test.recorded`, resource `invoice:123`, ID `person-exact`, data `[]` | JSON object error; no event added |
| 5 | Change data to `{"decimal":1.0,"integer":9007199254740993}` and submit | Exactly event102; raw numeric lexemes preserved in PostgreSQL by the final oracle |
| 6 | Repeat exactly the same event; then try the same ID with `{"changed":true}` | Identical retry leaves count102; changed retry conflicts without mutation |
| 7 | In the open form use ID `person-html`, actor `<img src=x onerror=window.__eventInjected=1>`, same action/resource and data `{"label":"नमस्ते 🌍"}` | Exactly event103; text stays literal, no image/script execution |
| 8 | Load remaining rows and filter `person-html`; open details | Literal actor visible, Unicode data intact, controls usable |
| 9 | Resize/open phone viewport, then tablet/desktop | Page stays within viewport; navigation/table can scroll internally; table columns remain reachable |
| 10 | Simulate offline network, Refresh status, then reconnect | Verification becomes unavailable; no stale green result is retained |
| 11 | In another terminal touch `publish` inside the printed marker directory, then Refresh | In-process test publication drains all103events; coverage103/pending0 |
| 12 | Verify ledger and Download evidence | Visible103verified count and download feedback; inspect saved JSON yourself if testing filesystem download behavior |
| 13 | Sign out, then connect with synthetic reader | Session state/token field clears; append unavailable; read/export remains allowed |
| 14 | Review Security model | Limits about administrators, uncaptured events, source truth and independent trust remain explicit |

Finish the asserted fixture by creating its `done` marker in the printed directory. The Go test then independently checks103events, exact event102 data/event103 actor and103publication completions and removes its database/login roles. The operator separately stops/removes only their approved PostgreSQL fixture. Letting it time out is not a product failure or a completed test.

Keyboard Tab/Shift+Tab, visible focus, Escape/modal focus return, zoom, screen-reader behavior and actual OS-saved file contents deserve your independent checks. This review observed actual keyboard focus and download feedback, but does not claim a complete accessibility or OS save-dialog acceptance test.

## Backend, browser API and independent verifier repeat checks

Run these only against that disposable database, with installed cached dependencies; tests launch their own temporary local HTTP/TLS/process fixtures:

```sh
go test -p 1 -race -count=1 ./...
make compatibility-test tooling-test vault-template-test
```

Current compatibility includes schedules/reports as well as import/reconciliation/signing/publication/export. Real signed financial/report proof and source-built CLI checks include TestFinancialExportHTTPPostgresOfflineCLI and TestReportSnapshotsHTTPAndOfflineCLI. Reports are unapproved/not_assessed, missing inputs have null totals, initial selection stays frozen and explicit amendments preserve old versions. Examine their literal outcomes and trusted-key/floor negative cases in the linked evidence. Automated browser financial checks use actual authenticated browser HTTP/FormData/Blob APIs because those financial screens do not yet exist.

The permanent opt-in layout check requires separate local-server/browser permission and an empty evidence output directory:

```sh
python3 scripts/verify_layout_browser.py --output .local/owner-layout-results
```

Set AUDITPROOF_CHROME to an already installed Chrome/Chromium executable when the default macOS path is unsuitable. It installs nothing and needs no PostgreSQL. Four existing view layouts/long tenant metadata at three widths are checked; this layout fixture forces markup states and is not authentication/financial workflow proof.

Recovery/dump/restore needs additional approval for deliberate failures. The retained coordinator source and exact successful source/result hashes are in the review evidence; its fixture contract checks ownership labels and uses one disposable volume. Do not copy failure commands onto a real deployment. Clean database restore is not full cluster/global-role/key disaster recovery or power-loss proof.

## Still outside acceptance

Independent custody/administration, deployed TLS/proxy/UID/mount separation, measured load/soak/uptime targets, current vulnerability-advisory scanning, broader accessibility/cross-browser testing, wrong-tenant archive recovery, hardware power loss and future financial screens remain separate gates. A passing local journey is useful evidence, not release/security certification or proof of source bills.
