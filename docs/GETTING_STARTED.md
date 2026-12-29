# Run AuditProof from a fresh checkout

Updated December 26, 2026. This is the ordered operator/agent handoff for the current source. It describes setup; **a complete clean-install replay of this guide is still pending**. See [release readiness](RELEASE_READINESS.md) for acceptance gaps. The offline preparation helper below is not a signer, installer or trust verifier.

## Choose the job and environment

| Job | Required | Not required |
| --- | --- | --- |
| Independently verify an existing financial/report export | `auditproof` executable, JSON export and independently supplied public keyring, policy digest, tenant/run/report identity and minimum cycle | PostgreSQL, AWS, private signing key, running server or frontend tooling |
| Run the complete financial dashboard | PostgreSQL 18, four executables, restricted DB logins, named people, separate signer/publisher, retained storage and verifier access, protected configuration and HTTPS for deployment | Node frontend service, npm dependencies, vendor account, customer documents for the synthetic demo |
| Develop or reproduce tests | Go 1.26.12, Git, make, Python 3; Node for frontend checks; explicitly approved DB/browser fixtures for integration checks | A global Codex/Gemini installation or personal `.local/` contents |

Build targets are macOS arm64 and Linux arm64/amd64; final-candidate platform acceptance remains open. Native Windows executables are not in that matrix. Windows users need a Linux environment such as WSL2 for source workflows; the [Windows handoff](../handoff/windows-calibration/HANDOFF.md) is specifically for calibration, not a product installer. Docker/OrbStack is optional if PostgreSQL is supplied another way. macOS does not run systemd; the [systemd examples](../deploy/systemd/) target Linux. A physical second machine is not required for a local functional check. Independently administered custody is a separate requirement, not established by two accounts controlled by one person.

For agents: read [AGENTS.md](../AGENTS.md) and [current state](PROJECT_STATE.md); obtain bounded authorization before services, migrations of existing installations, cloud writes or installations. For people: the same resource ownership and secret-handling instructions apply; no AI agent is needed to operate the program. Stop at a failed prerequisite. Do not weaken validation or reset accepted history to proceed.

## 1. Obtain source and build tools

Obtain the owner-provided repository and selected commit, then run from its root. Check `git rev-parse HEAD` and `git status --short` and record any local edits. A source checkout contains migrations, embedded assets, runbooks, sample CSVs and tests. It deliberately excludes personal `.local/` caches, credentials, databases, keys and ready-to-run customer configuration. Do not copy those directories from another developer.

Install Go **1.26.12** for the host OS/architecture through your approved provisioning process; official distributions are at <https://go.dev/dl/>. A fresh checkout does not contain the owner's ignored compiler. Put the reviewed compiler on this shell's PATH, or use its absolute path. Verify `go version` before building; `go.mod` expresses a minimum and is not a security patch policy. [Toolchain guidance](SECURITY_TOOLCHAIN.md) explains the local-versus-global distinction.

```sh
go version
GOTOOLCHAIN=local go mod download
GOTOOLCHAIN=local go mod verify
GOTOOLCHAIN=local make build signer-build publisher-build vault-build
GOTOOLCHAIN=local go build -trimpath -o bin/prepare-trust-inputs ./scripts/prepare-trust-inputs
```

`go mod download` requires approved network access if dependencies are not already cached. Use `GOPROXY=off GOSUMDB=off` only for an already populated offline cache; a clean machine cannot download modules with those settings. Do not modify `go.mod` to make a different toolchain pass. Node is for developer checks, not dashboard hosting. The fifth executable is an optional operator preparation utility; the four product executables remain `auditproof`, `auditproof-signer`, `auditproof-publisher` and `auditproof-vault`.

## 2. Provision PostgreSQL and separate capabilities

Provision an isolated PostgreSQL **18** database through the customer's approved process. The [migration runbook](DATABASE_MIGRATIONS.md) describes fresh setup, supported upgrades and refusal conditions. Do not run the legacy `compose.yaml` or execute migration001 directly expecting a current financial installation.

With writers stopped and the dedicated migration DSN supplied privately in `AUDITPROOF_ADMIN_DATABASE_URL`:

```sh
bin/auditproof migrate
```

The command applies and checks migrations through **009**; it does not create customer LOGIN credentials. In a separately authenticated administrative `psql -X` session, create separate fresh service logins (names below are examples):

```sql
CREATE ROLE auditproof_api LOGIN;
CREATE ROLE auditproof_signer LOGIN;
CREATE ROLE auditproof_worker LOGIN;
CREATE ROLE auditproof_mfa_operator LOGIN;
GRANT auditproof_app TO auditproof_api;
GRANT auditproof_reader TO auditproof_signer;
GRANT auditproof_publisher TO auditproof_worker;
GRANT auditproof_mfa_admin TO auditproof_mfa_operator;
\password auditproof_api
\password auditproof_signer
\password auditproof_worker
\password auditproof_mfa_operator
```

Use interactive password prompts or your secret manager, never literal passwords in SQL files/history. Provision database CONNECT and network access as needed for these identities without extra schema ownership, table writes or cross-group grants. Use each LOGIN directly; masking privileged access with `SET ROLE` is rejected. API uses only its app DSN; signer uses `AUDITPROOF_SIGNER_DATABASE_URL`; publisher uses `AUDITPROOF_PUBLISHER_DATABASE_URL`; migration/MFA-admin DSNs never belong in those service environments. MFA administration does not inherit app, reader, publisher or owner roles.

For hardened remote connections use verified PostgreSQL TLS and a trusted CA. The documented protected local socket exception is not permission for remote plaintext. Follow [deployment operations](DEPLOYMENT_OPERATIONS.md) for actual DSN/file checks.

## 3. Prepare private paths and named people

The examples below use `/srv/auditproof` as a placeholder for operator-created, trusted physical paths. On macOS choose a writable location under your own home; do not use symlinked `/tmp` aliases for signer journals. Create private directories with mode0700 and appropriate separate service ownership. Secret files use0400/0600; do not change global permissions or run the API as root to solve access errors.

Keep distinct locations for API config, operator token delivery, signer private keys, public signer journal, publisher accepted journal and MFA state key. The API must not read signer private keys or modify protected accepted state. Journal files called “public” contain no signing key but remain protected; cross-UID transfer/mount ownership needs an explicit arrangement. [Deployment isolation](DEPLOYMENT_OPERATIONS.md) describes that boundary.

Create a named preparer and a separate real reviewer using already private config/token directories:

```sh
bin/auditproof identity add --policy /srv/auditproof/api/auth.json \
  --principal-id preparer-alice --tenant demo --kind human --roles preparer \
  --token-file /srv/auditproof/operator/alice-token
bin/auditproof identity add --policy /srv/auditproof/api/auth.json \
  --principal-id reviewer-bob --tenant demo --kind human --roles reviewer \
  --token-file /srv/auditproof/operator/bob-token
```

The first add can create a new policy; it does not overwrite an existing identity/token. Retain stable principal identities for maker/checker rules. See [access operations](ACCESS_OPERATIONS.md) for auditor/machine scopes, rotation and revocation. A preparer token is not a generic append credential. Do not use `auditproof init` as a retained-mode installer: it creates a different, legacy checkpoint reference setup.

Choose MFA explicitly. For MFA-required operation prepare the realm, separately backed-up state key, protected policy marker and matching RP/origin using the dedicated operator login and the [MFA procedure](MFA_OPERATIONS.md). Do not start the API yet: retained genesis must be ready first. Complete browser enrollment and separate passkey login after service startup in step6; issue the expiring enrollment tickets when the people are ready, rather than before lengthy storage provisioning. The API gets its normal app DSN and the configured MFA state key, not the MFA administrator DSN. Deliver enrollment tickets separately from human tokens. Token-only reference use must be labelled non-MFA. `reference`/`hardened` deployment and MFA are separate configuration choices; do not silently disable MFA to make a demo work.

## 4. Prepare canonical public bootstrap artifacts

Do this only for a new, empty tenant history, before the API accepts events. Run signing operations in the signer context, keeping the private key away from API/publisher. Use new filenames and private parent directories. In the following shell, `umask` and noclobber prevent broadly readable/overwritten redirected outputs; stop on any error and inspect partial output before retrying. No automatic cleanup of an existing journal or key is safe.

```sh
set -eu
umask 077
set -C
bin/auditproof-signer keygen \
  --private-key /srv/auditproof/signer/private.key \
  --public-key /srv/auditproof/operator/public.key
bin/prepare-trust-inputs keyring --tenant demo --key-id signer-1 \
  --public-key /srv/auditproof/operator/public.key \
  > /srv/auditproof/operator/keyring.json
```

The helper constructs only an initial single-active-key policy with sequence0 using `truststate.EncodeKeyring`. It is not a rotation tool. Compute its exact file SHA256 with Python 3, then independently review/pin that policy and public key through the operator's trusted channel:

```sh
python3 -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' /srv/auditproof/operator/keyring.json
```

Use the reviewed digest in place of `PINNED_POLICY_SHA` below. It is public metadata, not a password. A digest copied solely from an untrusted bundle is not an independent pin.

```sh
bin/auditproof-signer genesis --tenant demo \
  --keyring /srv/auditproof/operator/keyring.json --policy-sha PINNED_POLICY_SHA \
  --private-key /srv/auditproof/signer/private.key \
  > /srv/auditproof/operator/genesis-output.json
bin/prepare-trust-inputs receipt --input /srv/auditproof/operator/genesis-output.json \
  > /srv/auditproof/operator/canonical-genesis-receipt.json
python3 -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' /srv/auditproof/operator/canonical-genesis-receipt.json
```

## 5. Provision storage, then bootstrap and retain genesis

Before creating the initial signed state, provision the customer-selected AWS S3 Object Lock/KMS backend and distinct scoped publisher/verifier profiles using the [AWS setup runbook](VAULT_AWS_SETUP.md). The full financial path currently requires retained trust; a local fake, legacy Compose setup or unsigned JSON file is not a substitute. AWS provisioning, charges and locked-object retention require separate operator decisions. Choose a future absolute retention deadline and protect restart floors; do not promise independent custody from same-person administration.

Create the complete `auditproof-runtime-trust-v1` configuration described in [publication operations](PUBLICATION_OPERATIONS.md). Insert your tenant, independently pinned keyring digest, protected accepted-journal path, storage account/bucket/KMS/prefix, verifier profile, retention and freshness policy. Prepare the configuration now; fill the initial state digest immediately after the following signer step. Use distinct process credentials and read-only API inputs. The example values in that runbook are placeholders, not supplied credentials. Finish backend provisioning, credential checks and operator review before the time-sensitive steps below. The initial signed state must still be fresh when publisher bootstrap verifies it (default maximum age60s). Do not spend that window creating AWS resources. If a bootstrap outcome is uncertain or the pinned initial state has become stale, stop and reconcile the existing journals with the signer/publication protocol; do not overwrite journals, rewind state, regenerate keys or enlarge freshness limits to conceal the failure.

Independently review/pin this receipt digest as `PINNED_GENESIS_SHA`. Supply only the restricted signer DSN privately to the signer process. Select a fresh, stable UTC microsecond timestamp, for example `2026-12-26T12:34:56.123456Z` as a **shape, not a timestamp to reuse**; generate/select the actual current value immediately before bootstrap, within the configured freshness window. Record it once for an ambiguous retry.

```sh
bin/auditproof-signer bootstrap --tenant demo \
  --keyring /srv/auditproof/operator/keyring.json --policy-sha PINNED_POLICY_SHA \
  --private-key /srv/auditproof/signer/private.key \
  --state-dir /srv/auditproof/signer-public/journal \
  --genesis-sha PINNED_GENESIS_SHA --issued-at ACTUAL_STABLE_UTC_TIMESTAMP \
  > /srv/auditproof/operator/bootstrap-output.json
bin/prepare-trust-inputs state --input /srv/auditproof/operator/bootstrap-output.json \
  > /srv/auditproof/operator/canonical-genesis-state.json
bin/prepare-trust-inputs receipt --input /srv/auditproof/operator/bootstrap-output.json \
  > /srv/auditproof/operator/bootstrap-receipt.json
cmp /srv/auditproof/operator/canonical-genesis-receipt.json /srv/auditproof/operator/bootstrap-receipt.json
python3 -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' /srv/auditproof/operator/canonical-genesis-state.json
```

Pin the resulting state digest independently. The helper uses strict existing receipt/state decoders and encoders and emits canonical bytes **without a terminal newline**. It rejects later states/non-genesis receipts. Signer stdout is a JSON envelope; **do not redirect the entire envelope into publisher `--state` or `--receipt` inputs**, pretty-print the extracted files or append newlines. Formatting is not signature verification, freshness verification, custody or pin discovery. Publisher bootstrap still verifies its independently supplied inputs and storage readback. The helper does not read the DB, sign, copy private keys or write runtime state. For offline tests it can be run from source with `go run ./scripts/prepare-trust-inputs` followed by the same mode/flags.

Fill `genesis_state_sha256` with the independently pinned state digest in the prepared config, then run publisher bootstrap promptly using the extracted files:

```sh
bin/auditproof-publisher bootstrap --config /srv/auditproof/publisher/runtime-trust.json \
  --tenant demo --publisher-profile CUSTOMER_PUBLISHER_PROFILE \
  --state /srv/auditproof/operator/canonical-genesis-state.json \
  --receipt /srv/auditproof/operator/canonical-genesis-receipt.json \
  --genesis-sha PINNED_GENESIS_SHA --confirm-retained-writes
```

This command performs retained writes. Do not execute before approval of the actual backend/retention. Missing/stale/inconsistent trust is a stop condition; never increase freshness limits just to hide a stalled deployment.

## 6. Start the supervised services and check readiness

Use the exact [deployment command](DEPLOYMENT_OPERATIONS.md) with your app DSN file, auth directory, runtime-trust config and direct TLS/origin. If MFA is enabled, add its documented required-mode/RP/key flags. Reference HTTP is only for the explicitly isolated loopback development case; it is not a production TLS deployment. No separate frontend server is needed: open the configured origin in a browser.

Run the signer and publisher under separate operator-managed supervision. The signer is one-shot: it signs events **and fresh idle checkpoints**, using the exact previous-state digest and stable issued-at per request. A publisher `run` loop alone cannot generate signatures. Follow [signer operations](SIGNER_OPERATIONS.md) and [publication ordering/retries](PUBLICATION_OPERATIONS.md); retain exact request identity on uncertain outcomes. Arrange signing/publishing cadence within the customer's freshness policy and monitor pending work. The [schedule worker](SCHEDULE_OPERATIONS.md) is additionally required for automatic report captures; the API does not start these workers for you.

Check `/healthz` or `auditproof probe --mode liveness` for DB liveness. In token-only mode, an appropriately scoped bearer credential can use `auditproof probe --mode readiness` as documented in the deployment runbook. In MFA-required mode the readiness CLI cannot authenticate: human/legacy bearer requests are rejected and machine scopes do not include `events:read`. After completing browser enrollment and a separate passkey login using the [MFA procedure](MFA_OPERATIONS.md), use that authenticated same-origin browser session to GET `/api/readiness` instead (for example, a same-origin DevTools `fetch("/api/readiness").then(r => console.log(r.status))` prints only the status). Do not create an extra bearer scope or disable MFA to enable the probe. Readiness200 requires valid retained state with no unanchored tail; pending work is not a successful readiness result. Log in as the preparer using the selected MFA or reference flow, then follow the [synthetic CSV demo](DEMO_WALKTHROUGH.md), with a separate reviewer. Independently verify exports with the pinned public inputs. The sample year2000 report step requires a suitable existing capture; do not fabricate it or change clocks.

## 7. Deliver and clean up deliberately

Record the actual revision, tool/platform versions, selected modes, commands, results, hashes, failures and remaining gaps. A setup document, cross-built binary or unit test does not establish a clean installation or production readiness. Use the [submission checklist](evidence/SUBMISSION.md) and [Codex Evidence Pack](BUILD_EVIDENCE.md) for evaluation evidence; owner alone publishes/submits. Keys, DSNs, token files, enrollment tickets, customer records and private planning never belong in Git or public evidence.

For temporary demos stop only approved owned processes/resources. For a persistent installation preserve DB data, signing/accepted journals, public policy/floors and separately protected private/MFA keys under the [backup/restore procedure](BACKUP_RESTORE_OPERATIONS.md). Expired retention does not automatically delete objects. Never use test cleanup commands against customer data.


December28 operator cross-check: [handoff](OPERATOR_HANDOFF.md) consolidates role/private-asset/recovery/delivery responsibilities. The [Phase7.4 record](evidence/phase7/2026-12-28/operations/README.md) tracks command/source review and notice/privacy checks; it does not convert the pending full retained installation into a pass.
