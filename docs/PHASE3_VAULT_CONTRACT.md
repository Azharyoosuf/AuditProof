# Phase 3.3 AWS vault adapter contract

2026-12-03. Owner authorized3.3, selected AWS S3 with setup still needed, and separately approved temporary local HTTP/TLS fixtures (cached object-storage container only if useful). Cache has no object-storage image; no image download/container is needed. No AWS account access/provisioning, bucket creation, KMS/role changes, live upload or retention duration is authorized. Customer chooses retention. Local protocol tests never pass the real independent-custody gate.

## Outcome and boundaries

Implement one customer-owned S3 general-purpose bucket backend using official AWS SDK Go v2, version-specific COMPLIANCE retention, SSE-KMS, conditional no-clobber upload, explicit owner/role context, verified version-pinned readback and bounded/sanitized operations. Reference pins/source bytes remain unchanged. No database schema, signing private-key or queue/API state transition change. Publish/status returns only `version_retention_verified`, not independently anchored/latest/capture-complete. Signature/history acceptance remains truststate/signer caller responsibility; canonical bytes/SHA alone do not prove event truth.

Prepare a reviewable infrastructure template/runbook and real validation command.3.3 remains awaiting real AWS acceptance until owner supplies independently administered account/region/bucket/profile/retention inputs and separately authorizes irreversible resources/writes. No invented AWS connection, admin separation or retention enforcement evidence.

## Dependencies and configuration

Root alone owns go.mod/go.sum. Pin official Go v2 GA modules: core1.41.11, config1.32.22, credentials1.19.21, sts1.43.1 (existing cache family), service/s3 v1.102.0 (verified official tag, supports required conditional/ObjectLock APIs). Go1.26 unchanged. Module downloads if required go into task temporary module cache, not a global install; no @latest or custom SigV4.

Package internal/vault. Config fields (Go strings, JSON snake_case order): Region, OwnerAccount, Bucket, Prefix, KMSKeyARN, PublisherRole, VerifierRole, Profile, TenantID. Require explicit profile for production credential loading; role names distinct/simple IAM names, account12digits, standard commercial AWS partition only; bucket DNS label without dots, bounded prefix with safe slash components. KMS full key ARN must match region/account, no alias. Validate tenant with ledger policy. Production S3/STS endpoints are explicit official HTTPS regional endpoints, ignoring arbitrary endpoint environment redirects. TLS>=1.2, no redirect, timeout/bounded SDK attempts; no credential/request-body logging. Test-only client injection is unexported, with static synthetic credentials and loopback TLS.

Authenticate expected assumed-role STS caller/account, never root/user/arbitrary role. Publisher and verifier are separate configured roles/profiles. Every preflight checks account/role, Versioning Enabled, ObjectLock Enabled, all four public-access blocks, BucketOwnerEnforced ownership and default aws:kms/full pinned key ARN. No method creates resources, deletes versions/markers, changes policies/retention/keys, sets ACLs or bypasses governance. IAM template/real checks must additionally prevent nonconditional overwrite, deletes and shortening; client checks alone do not prove least privilege or independent administration.

## Shared API and artifact rules

```go
const ReferenceFormat = "auditproof-s3-version-v1"
type Config struct { Region, OwnerAccount, Bucket, Prefix, KMSKeyARN, PublisherRole, VerifierRole, Profile, TenantID string }
type Artifact struct { Kind, TenantID, Identity, SHA256 string; Bytes []byte }
func Prepare(kind,tenant string,body []byte,expectedSHA string)(Artifact,error)
type Reference struct {
 Format, Region, OwnerAccount, Bucket, Key, VersionID, TenantID, Kind, Identity, SHA256 string
 RetainUntil time.Time
 KMSKeyARN string
}
func EncodeReference(Reference)([]byte,error)
func DecodeReference([]byte)(Reference,error)
func ObjectKey(Config,Artifact)(string,error)
type Publisher struct { /* private SDK clients */ }
type Verifier struct { /* private SDK clients */ }
func NewPublisher(context.Context,Config)(*Publisher,error)
func NewVerifier(context.Context,Config)(*Verifier,error)
func (*Publisher) Preflight(context.Context)error
func (*Verifier) Preflight(context.Context)error
func (*Publisher) Publish(context.Context,Artifact,time.Time /* owner-selected required retain-until */)(Reference,error)
func (*Verifier) Verify(context.Context,Reference,string /* independently expected SHA */,time.Time /* required minimum retain-until */)([]byte,error)
```

Root owns artifact.go/reference encoding, CLI/dependency integration. Adapter lane owns s3.go/config.go and tests; artifact root interfaces above remain stable. Config JSON can use same fields/order; tests may directly construct it. Export stable errors ErrInvalid, ErrConflict, ErrUnverified, ErrUnavailable with errors.Is, no nested SDK/cloud payloads in public errors.

Artifact types only receipt/state/result/keyring, max2MiB overall and existing type-specific strict canonical decoders. Caller-supplied expected lowercase SHA64 is mandatory and compared to exact body bytes; tenant comes from server/operator policy, not inferred authority. Identity is derived: receipt event sequence as20decimal, state checkpoint sequence20decimal, keyring bodySHA64, result SHA256(previousStateSHA+":"+state.KeyringSHA256). Only commitments/public policy, no raw event/source archive upload here. Revalidate/copy artifact before I/O; no caller aliasing. Object key prefix/v1/base64url(tenant)/kind/identity.json; no external key override.

Reference uses declared snake_case canonical JSON order, no omitted keys/whitespace, max8192, duplicate/unknown/trailing/alternate rejection. VersionID nonempty/notnull/bounded1024 safeUTF8. Region/account/bucket/namespace/KMS/tenant/type/identity must match independent config and decoded expected artifact; SHA is independently provided, not trusted from object metadata. Ref is a locator/proof input, not signed latest-state authority.

## Publication and read verification

Required retain-until explicit UTC seconds, future and never invented from licensing/calendar year. PUT expected owner, If-None-Match *, ObjectLockMode COMPLIANCE/date, SSE aws:kms/full ARN, ContentType application/json, explicit precomputed SHA256 checksum. No multipart needed <=2MiB. No success from PUT alone: require nonnull version ID then exact-version GET + GetObjectRetention. GET bounded full bytes, canonical artifact/expectedSHA/checksum/VersionID/encryption/KMS context and actual COMPLIANCE retention >=required and stillfuture. ETag is not a SHA authority. No unversioned final verification or silently accepted weak/expired metadata.

On412 or ambiguous lost upload response, bounded latest HEAD may discover a candidate VersionID ONLY; then verify that exact version/body/retention against the original expected artifact. Wrong content/metadata is conflict, never overwrite.409 is retryable bounded failure; caller can retry same identity. If candidate discovery fails, return unverified/unavailable, never fake retained success. Delete markers/newer versions do not rewrite a previously pinned version; no discovery claim of newest accepted trust. Bucket policy must deny deletes/nonconditional puts, and real AWS tests must demonstrate this. Reading an old correctly pinned version does not assert latest history.

All operations have caller cancellation, max30s operation context, SDK max2attempts, HTTP timeout10s, response limits. No external network in offline tests, no runtime fake fallback. Distinct verifier only exposes readonly interface but actual cloud role permissions still require live tests. Explicitly distinguish region/account headers from independent administration proof.

## Infrastructure lane and acceptance

Infrastructure lane owns deploy/aws-vault.template.json + docs/VAULT_AWS_SETUP.md + scripts/test_vault_template.py. Parameterized CloudFormation, not executed. Owner-supplied bucket name, retention days (no default), role trust principals/externalID, prefix, role names. Versioning/ObjectLock COMPLIANCE/default retention, publicblock/owner-enforced, KMS encryption/rotation, dedicated least-privilege publisher and verifier roles, no signing key. Separate customer admin role/environment mandatory. Deny insecuretransport, unexpected encryption/key, deletes/bypass/policy/retentioncontrol to runtime roles and nonconditional put; restrict retained upload duration and prefix. Retain deletion policies for bucket/key, no lifecycle auto-purge. Validate policy syntax/resources/actions/required parameters with synthetic tests. Account closure or KMS destruction/admin trust compromise remain stated limits; do not claim regulatory certification or irreversible safety from a template alone.

Local acceptance: actual pinned SDK against temporary TLS S3/STS protocol fixtures; request signatures/header/owner/encryption/condition/version/retention, successful publish/read/replay, changed-body conflicts, lostresponse recovery, governance/short/stale/missing versions/keychecksum/body/oversize failures, cancellation/deadline/service denial, unknown fields/unsafe input, readerrole mismatch. No real S3 invariants claimed from simulator. Root fullgofmt/vet/race-p1/build/modules/frontend/tooling, independent security review, SDKprovenance and raw failures/skips saved. DBcases skip when no new PGfixture approved; unchanged history/migrations remain protected. Real acceptance requires actual owned bucket/roles and explicit permission to PUT/negative delete/retention tests on dedicated synthetic versions with owner-chosen lock duration. Until then3.3 is implementation-tested locally and real-custody pending, not complete.

## Primary references inspected

AWS [Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html), [conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html), [PutObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html), [GetObjectRetention](https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObjectRetention.html), [Go checksums](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/s3-checksums.html), official SDK service/s3/v1.102.0 go.mod. Versioning can add newer versions/delete markers despite retained old versions; always verify exact VersionID. Compliance prevents protected-version deletion/shortening, not account closure, KMS loss or presentation of an old valid snapshot.

AWS IAM refinements confirmed before template implementation: explicit ObjectLock headers on initial PutObject require publisher PutObjectRetention permission. Scope it to COMPLIANCE/prefix/owner-selected minimum/maximum remaining days; native COMPLIANCE prevents shortening, but bounded extensions remain possible. Do not deny that action globally or invent if-none-match conditions for unsupported retention actions. KMS GenerateDataKey+Decrypt may be required for checksum-enabled version reads; constrain both via S3 service/CallerAccount/object encryption context. Bucket keys remain disabled to preserve object-prefix context. The verifier is S3-readonly, not an unqualified statement of zero KMS data-key capability. CloudFormation Rules cannot compare numeric retention ordering; offline parameter validation plus independent admin review must enforce min<=default<=max before change-set review. No custom cloud validator is installed or executed.
