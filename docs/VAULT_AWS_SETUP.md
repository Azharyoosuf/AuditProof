# Customer AWS vault setup — reference and live-test limits

Latest2026-12-03: the unchanged template was subsequently deployed to one explicitly approved dedicated same-account Sydney test fixture. Actual SDK/CLI version/retention checks and rejection tests are recorded in [live evidence](evidence/phase3/2026-12-03/aws-live/README.md), including failed expectations, retained resources and unproven independent custody. This is not a production/customer deployment or complete3.3 acceptance. Current private inventory is .local/aws-vault-live/resource-inventory.json; one version expires2026-12-05T07:50:38Z, with no automatic cleanup. The historical preparation scope and example commands below remain reference material, not blanket authority for additional resources.

Prepared 2026-12-03 for Phase3.3 (historical preparation status). The [template](../deploy/aws-vault.template.json)
was then an unexecuted customer-owned S3/KMS reference. At preparation time only local structural/synthetic
permission checks had run; no AWS account, profile, credentials, resources or
retention setting had been accessed. The later live-test evidence above supersedes that scope; **independent-custody acceptance remains pending.** Local
HTTP/TLS fixtures and this template cannot establish independent administration
or actual COMPLIANCE enforcement.

The owner must supply a separate vault administration environment/account,
commercial AWS region, globally unique new bucket name, namespace, dedicated
publisher/verifier role names, their existing assuming role ARNs and coordinated
external IDs, administrator/CloudFormation execution role ARN, explicit profiles,
and retention minimum/default/maximum days. Each artifact also needs an explicit
owner-approved future retain-until UTC timestamp. None has a default. Provisioning,
charges, account access and synthetic locked-version/negative tests require
separate owner authorization; preparing these files does not provide it.

## Template and trust boundary

The template creates two assumed roles, a symmetric encryption KMS key, one
versioned/Object-Lock-enabled general-purpose bucket, scoped IAM policies and a
bucket policy. It creates no signing key, compute service, API credential,
telemetry, lifecycle expiration or automatic purge. The bucket uses
BucketOwnerEnforced ownership, all four public-access blocks, SSE-KMS with the
full created key ARN and COMPLIANCE default retention. Bucket and key have both
`DeletionPolicy: Retain` and `UpdateReplacePolicy: Retain`; retained resources
continue to incur charges. These CloudFormation attributes are not an
administrator-proof deletion lock. [CloudFormation retention semantics](https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-attribute-deletionpolicy.html).

The customer vault administrator must be distinct from the runtime and database
administrators in actual credentials, devices/accounts and recovery authority.
Role names, external IDs or an owner-account header do not prove that separation.
The existing administrator role must be in the bucket/key account and be the
reviewed CloudFormation execution identity. Its trust must allow the customer's
approved CloudFormation use. KMS policy lockout safety remains enabled; resolve
execution-role/key-policy errors instead of bypassing it. The administrator can
change policy or disable/delete the key; account closure and KMS loss can defeat
access even while objects remain retained. [KMS resource and safety settings](https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-resource-kms-key.html),
[Object Lock and encryption limits](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock-managing.html).

Runtime permissions are intentionally separate:

| Role | S3 rights inside the selected `prefix/v1/` | Limits |
| --- | --- | --- |
| Publisher | Conditional `PutObject`, bounded `PutObjectRetention`, version reads, retention reads, unversioned `GetObject` for recovery HEAD | No list, delete, bypass, ACL, legal-hold/tag mutation or bucket administration |
| Verifier | `GetObjectVersion`, `GetObjectRetention`, bucket safeguard reads | No unversioned body read, upload, list or mutation |

Both roles can read bucket versioning, Object Lock, public blocks, ownership and
encryption settings. IAM authorizes HEAD through `GetObject`, so the publisher's
recovery HEAD grant also permits an unversioned GET; the adapter still verifies
only pinned version bodies. Retention-read permission itself is not restricted
to a VersionId by this template; the client always supplies one. Specific-version
body reads use `GetObjectVersion`. [GetObject permissions](https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObject.html),
[HeadObject permissions](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html).

S3 uses `PutObjectRetention` authorization for an initial PUT that explicitly
sets lock retention. The publisher therefore receives that permission only for
COMPLIANCE mode and the owner's minimum/maximum remaining-day interval. The same
grant can permit later bounded extensions. Native COMPLIANCE prevents shortening
or removing the protected version's retention; this template does **not** claim
that every standalone retention request is denied. The verifier receives no such
grant. Conditional-create and encryption conditions apply only to `PutObject`,
not to the retention action. [S3 action/resource/condition matrix](https://docs.aws.amazon.com/service-authorization/latest/reference/list_s3.html),
[COMPLIANCE semantics](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html).

The bucket denies missing/nonliteral-`*` conditional headers, missing/wrong SSE
algorithm/key, missing retention dates, non-COMPLIANCE mode, missing/out-of-bounds
remaining days and event-hold overrides. The unconditioned creation denial also
blocks multipart initiation and copy paths; this adapter uses one bounded PUT.
`If-None-Match: *` provides no-clobber creation, while versioning alone permits
additional versions. The runtime roles are explicitly denied object deletion,
governance bypass and bucket policy/retention-default/encryption/lifecycle
administration. [Conditional-write enforcement](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes-enforce.html),
[PutObject conditional behavior](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html).

Both runtime roles have only `kms:GenerateDataKey` and `kms:Decrypt` on this key,
constrained to the owner's account, regional S3 `kms:ViaService` and object ARN
namespace encryption context. These permissions support checksum-enabled
SSE-KMS reads as well as publisher uploads; they do not grant S3 writes to the
verifier. Bucket Keys are disabled so the encryption context remains the object
ARN. Enabling Bucket Keys would change that context and fail these policies;
do not broaden the context to hide a mismatch. [KMS service conditions](https://docs.aws.amazon.com/kms/latest/developerguide/conditions-kms.html),
[S3 encryption context](https://docs.aws.amazon.com/AmazonS3/latest/userguide/UsingKMSEncryption.html),
[Bucket Key context changes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/bucket-key.html).

The roles trust exact existing IAM-role principals with `sts:ExternalId`; neither
account root nor a wildcard/user principal is accepted as a template parameter.
The source role still needs its own `sts:AssumeRole` authorization. External IDs
are coordinated trust context, not bearer secrets or evidence that separate
humans hold the roles. Keep profiles and credentials outside the repository.
[Assumed-role external IDs](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_common-scenarios_third-party.html).

## Offline owner-parameter and template review

Run from the repository root, without an AWS session:

```sh
python3 scripts/test_vault_template.py
```

This checks structure, retain/no-purge safeguards, required parameters, resource
cycles, selected action/condition applicability and synthetic allow/deny cases.
Its small policy evaluator covers only operators used here; it is neither AWS IAM
simulation nor CloudFormation service/schema validation. Passing does not prove
that AWS accepts/deploys this template or enforces the intended privileges.

Prepare a private local `owner-vault-parameters.json` CloudFormation parameter
array containing every required parameter, with no `UsePreviousValue`. Do not
put real profiles, account details or secrets in Git. The required keys are:

```text
BucketName, Prefix, MinRetentionDays, DefaultRetentionDays, MaxRetentionDays,
PublisherRoleName, PublisherTrustedRoleARN, PublisherExternalID,
VerifierRoleName, VerifierTrustedRoleARN, VerifierExternalID,
VaultAdministratorRoleARN
```

Entries use the standard form `{"ParameterKey":"Prefix","ParameterValue":"OWNER_VALUE"}`.
All retention values must be positive whole days, at most36500, and satisfy
`MinRetentionDays <= DefaultRetentionDays <= MaxRetentionDays`. The upper bound
is a technical template limit, not a recommended or statutory retention period.
Choose an interval that accommodates real request transit time and S3's
remaining-day evaluation; recheck exact retain-until readback, never round or
shorten it silently. [Object Lock retention bounds](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock-managing.html).

Validate the actual proposed values locally before cloud review:

```sh
python3 scripts/test_vault_template.py --parameters /OWNER/PRIVATE/owner-vault-parameters.json
```

CloudFormation's Rules enforce the declared role-name/principal separation.
They do not offer numeric inequality functions, so the local parameter checker
and administrator review enforce retention ordering. An inverted interval can
otherwise deploy and deny uploads. The template provides no custom resource or
unreviewed provisioning callback. The customer must also verify that the chosen
administrator ARN belongs to the deployment account, the source identities are
independent, the region is commercial AWS, and all names are acceptable to AWS.
[CloudFormation Rules functions](https://docs.aws.amazon.com/AWSCloudFormation/latest/UserGuide/rules-section-structure.html).

## Nonexecuted cloud validation and provisioning steps

**Reference examples; actual executed test commands/results are in the live evidence above.** These commands require owner-supplied
profiles/values and approval for the stated account actions. Use an existing,
reviewed AWS CLI installation; this work did not install or configure one.
The uppercase shell variables below are deliberately unset placeholders, not
provided AWS connections. Reject empty/wrong values before use. Disable or review
endpoint overrides; the application's production adapter pins official endpoints.

After separately authorizing read-only AWS access, confirm the administration
identity and ask CloudFormation to validate syntax:

```sh
aws --profile "$VAULT_ADMIN_PROFILE" --region "$VAULT_REGION" sts get-caller-identity
aws --profile "$VAULT_ADMIN_PROFILE" --region "$VAULT_REGION" cloudformation validate-template \
  --template-body file://deploy/aws-vault.template.json
```

Syntax validation does not prove policy/resource semantics or create resources.
After explicit owner approval to create the change set and eventually provision
irreversible/cost-bearing resources, prepare and review the full change set:

```sh
aws --profile "$VAULT_ADMIN_PROFILE" --region "$VAULT_REGION" cloudformation create-change-set \
  --stack-name "$VAULT_STACK" --change-set-name "$VAULT_CHANGE_SET" --change-set-type CREATE \
  --template-body file://deploy/aws-vault.template.json \
  --parameters file:///OWNER/PRIVATE/owner-vault-parameters.json \
  --capabilities CAPABILITY_NAMED_IAM --role-arn "$VAULT_ADMIN_ROLE_ARN"
aws --profile "$VAULT_ADMIN_PROFILE" --region "$VAULT_REGION" cloudformation describe-change-set \
  --stack-name "$VAULT_STACK" --change-set-name "$VAULT_CHANGE_SET"
```

Review actual bucket/key account, region, role trust, permissions, retention
values, retention/cost consequences and lack of lifecycle deletion. The owner
then separately approves execution of that exact change set:

```sh
aws --profile "$VAULT_ADMIN_PROFILE" --region "$VAULT_REGION" cloudformation execute-change-set \
  --stack-name "$VAULT_STACK" --change-set-name "$VAULT_CHANGE_SET"
aws --profile "$VAULT_ADMIN_PROFILE" --region "$VAULT_REGION" cloudformation describe-stacks \
  --stack-name "$VAULT_STACK"
```

Use outputs to populate the application's explicit Config; no output by itself
proves independent custody. Publisher and verifier profiles must assume their
respective output roles with the correct external ID. Neither profile receives
the signing private key. Record reviewed principal/account evidence separately.
Do not invoke stack deletion as test cleanup: bucket/key are retained and locked
versions cannot be deleted before their retention permits it.

## Nonexecuted real acceptance on dedicated synthetic versions

First authorize the exact synthetic namespace, calls, negative tests and chosen
retain-until duration. A failed denial test can create an additional immutable
version or delete marker; retained test objects and their costs may outlive this
exercise. Do not test deletion, policy changes or key destruction on production
records. Never select a short duration on behalf of the owner.

For **each** publisher/verifier profile, capture STS identity and these bucket
checks, explicitly including expected owner:

```sh
aws --profile "$VAULT_RUNTIME_PROFILE" --region "$VAULT_REGION" sts get-caller-identity
aws --profile "$VAULT_RUNTIME_PROFILE" --region "$VAULT_REGION" s3api get-bucket-versioning --bucket "$VAULT_BUCKET" --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
aws --profile "$VAULT_RUNTIME_PROFILE" --region "$VAULT_REGION" s3api get-object-lock-configuration --bucket "$VAULT_BUCKET" --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
aws --profile "$VAULT_RUNTIME_PROFILE" --region "$VAULT_REGION" s3api get-public-access-block --bucket "$VAULT_BUCKET" --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
aws --profile "$VAULT_RUNTIME_PROFILE" --region "$VAULT_REGION" s3api get-bucket-ownership-controls --bucket "$VAULT_BUCKET" --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
aws --profile "$VAULT_RUNTIME_PROFILE" --region "$VAULT_REGION" s3api get-bucket-encryption --bucket "$VAULT_BUCKET" --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
```

Require the exact expected assumed role/account, Enabled versioning/ObjectLock,
all four public blocks, BucketOwnerEnforced ownership, and full pinned KMS key
ARN with Bucket Keys disabled. A different or user/root caller is a failure.

Use only a strict canonical synthetic receipt/state/result/keyring artifact,
with independently recorded SHA256 and a derived artifact identity/key. For
example, the public synthetic genesis receipt fixture is
`internal/receipts/testdata/genesis.json`; its tenant is `tenant-a`, whose base64url
namespace is `dGVuYW50LWE`, and its sequence identity is `00000000000000000000`.
Review that fixture against the current protocol before any upload. Set
`VAULT_OBJECT_KEY` to the approved prefix plus
`/v1/dGVuYW50LWE/receipt/00000000000000000000.json`; choose a fresh approved bucket/
namespace if that logical identity has already been published. `VAULT_BODY_SHA256_BASE64`
is the base64 encoding of the raw32-byte SHA256, not the hexadecimal text.

The following underlying service checks complement the application's actual
publish/verify command tests; they do not substitute for them:

```sh
aws --profile "$VAULT_PUBLISHER_PROFILE" --region "$VAULT_REGION" s3api put-object \
  --bucket "$VAULT_BUCKET" --key "$VAULT_OBJECT_KEY" \
  --body internal/receipts/testdata/genesis.json --content-type application/json \
  --expected-bucket-owner "$VAULT_OWNER_ACCOUNT" --if-none-match '*' \
  --server-side-encryption aws:kms --ssekms-key-id "$VAULT_KMS_KEY_ARN" \
  --object-lock-mode COMPLIANCE --object-lock-retain-until-date "$VAULT_RETAIN_UNTIL" \
  --checksum-algorithm SHA256 --checksum-sha256 "$VAULT_BODY_SHA256_BASE64"
```

Require a nonempty/non-`null` VersionId, then copy that exact value into the
independently recorded test reference. With the separate verifier profile:

```sh
aws --profile "$VAULT_VERIFIER_PROFILE" --region "$VAULT_REGION" s3api get-object \
  --bucket "$VAULT_BUCKET" --key "$VAULT_OBJECT_KEY" --version-id "$VAULT_VERSION_ID" \
  --expected-bucket-owner "$VAULT_OWNER_ACCOUNT" --checksum-mode ENABLED /OWNER/PRIVATE/verified-genesis.json
aws --profile "$VAULT_VERIFIER_PROFILE" --region "$VAULT_REGION" s3api get-object-retention \
  --bucket "$VAULT_BUCKET" --key "$VAULT_OBJECT_KEY" --version-id "$VAULT_VERSION_ID" \
  --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
cmp internal/receipts/testdata/genesis.json /OWNER/PRIVATE/verified-genesis.json
```

Require exact bytes/independently expected SHA, SHA256 response checksum, pinned
VersionId, SSE-KMS key, COMPLIANCE and actual RetainUntilDate at least the requested
future minimum. Capture raw responses privately with credentials removed. An
ETag, upload200 or a latest-version HEAD alone does not pass this gate.

Record the following real results, not just intended policy decisions:

| Dedicated synthetic test | Required observation |
| --- | --- |
| Repeat exact conditional PUT |412; original pinned version still verifies |
| Same logical key, changed body |Conflict; never replace recorded bytes/reference |
| Omit conditional header; wrong/missing SSE/KMS header; GOVERNANCE; too-short/too-long retention |Denied; inspect versions with admin authority for unexpected artifacts |
| Publisher unversioned delete and explicit-version delete |Denied; pinned version still readable and no unexpected marker |
| Shorten COMPLIANCE retention on the exact protected version |Denied; exact original retention readback retained |
| Verifier attempts upload/retention write/delete; publisher outside prefix |Denied |
| Wrong external ID/assuming role/account or verifier used as publisher |Denied/fail closed |
| Separate verifier retrieves exact version after publisher session is unavailable |Exact expected artifact remains verifiable without publisher credentials |
| KMS/bucket administrative mutation privileges |Review effective IAM/resource policies and harmless authorization/simulation evidence; do not disable/delete a real key as a negative test |

For approved synthetic deletion and shortening tests, the exact service calls are:

```sh
aws --profile "$VAULT_PUBLISHER_PROFILE" --region "$VAULT_REGION" s3api delete-object \
  --bucket "$VAULT_BUCKET" --key "$VAULT_OBJECT_KEY" --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
aws --profile "$VAULT_PUBLISHER_PROFILE" --region "$VAULT_REGION" s3api delete-object \
  --bucket "$VAULT_BUCKET" --key "$VAULT_OBJECT_KEY" --version-id "$VAULT_VERSION_ID" \
  --expected-bucket-owner "$VAULT_OWNER_ACCOUNT"
aws --profile "$VAULT_PUBLISHER_PROFILE" --region "$VAULT_REGION" s3api put-object-retention \
  --bucket "$VAULT_BUCKET" --key "$VAULT_OBJECT_KEY" --version-id "$VAULT_VERSION_ID" \
  --expected-bucket-owner "$VAULT_OWNER_ACCOUNT" \
  --retention "Mode=COMPLIANCE,RetainUntilDate=$VAULT_SHORTER_RETAIN_UNTIL"
```

The owner must choose `VAULT_SHORTER_RETAIN_UNTIL` as a valid future date shorter
than the protected date; to isolate native COMPLIANCE no-shortening behavior it
should still satisfy the selected policy interval. Do not include a bypass
header. Retention expiry alone does not request or authorize deletion.

## Operator command (after separate cloud authorization)

Build with `make vault-build`; `bin/auditproof-vault help` is offline. The command
does not create resources or pick a retention duration. Configure the flags below
from reviewed stack outputs and customer policy, never customer/browser fields.
Use a distinct explicit `--profile` for each expected role. Owner-controlled AWS
profiles are trusted executable configuration (including `credential_process`);
do not accept profiles supplied by event sources. The SDK may use the profile's
credential providers; the adapter pins regional S3 and STS service endpoints and
checks the resulting assumed-role account/name before object access.

```sh
bin/auditproof-vault preflight --as publisher \
  --region "$VAULT_REGION" --owner "$VAULT_OWNER_ACCOUNT" \
  --bucket "$VAULT_BUCKET" --prefix "$VAULT_PREFIX" --kms-key "$VAULT_KMS_KEY_ARN" \
  --publisher-role "$VAULT_PUBLISHER_ROLE" --verifier-role "$VAULT_VERIFIER_ROLE" \
  --profile "$VAULT_PUBLISHER_PROFILE" --tenant "$VAULT_TENANT"
```

For a specifically authorized synthetic upload, use the same configuration flags
with `put --artifact FILE --kind receipt --expected-sha SHA256 --retain-until UTC
--confirm-upload`. SHA256 must be independently trusted, not taken from remote
metadata. Supported kinds are receipt, state, result and keyring; source documents
are excluded. `put` stdout is the **exact canonical version-reference JSON**, with
no wrapper or newline. Redirect it to a new private local file, protect that file
from replacement and independently retain/pin it; never overwrite a prior trusted
reference. A failed or interrupted command can leave an empty/incomplete file;
accept it only after command success and independent verification. An upload can
remain retained even when the client reports failure. Retry the same identity and
expected bytes; do not choose a new identity to hide an ambiguous result.

Use the verifier profile and the same configuration flags with
`verify --reference FILE --expected-sha SHA256 --retain-until UTC`. This verifies
that exact version, expected bytes and minimum retention; output status explicitly
says `version_retention_verified_not_latest_or_anchored`. Preflight alone says
`configuration_preflight_verified_not_custody`. Neither authenticates signatures
or establishes newest accepted history. The caller must first apply the
truststate/signature/history policy; worker integration is Phase3.4. Public CLI
errors are static codes; preserve sanitized results, not credentials or private
account details, in the public Evidence Pack.

Until these actual AWS calls, independent administration/recovery checks and
application CLI acceptance have been authorized and recorded, Phase3.3 remains
**locally implementation-tested / real custody pending**. Version-retention
verification does not establish newest accepted history, source truth, event
capture completeness, regulatory compliance or recoverability of PostgreSQL
customer data. Compact commitments cannot reconstruct lost source records.
