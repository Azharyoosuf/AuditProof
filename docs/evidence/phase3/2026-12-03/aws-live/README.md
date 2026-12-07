# Phase3.3 real AWS behavior — same-account test increment

2026-12-03 (Asia/Kolkata). Owner replied “test it as well” directly to the explicit four-role/S3/KMS/CloudFormation/billing/two-day-lock question. Scoped execution approval then allowed creation. The earlier automatic rejection is retained in [setup preflight](../aws-setup-preflight/README.md). This increment verifies actual AWS behavior; **independent administrative custody/recovery and complete3.3 acceptance remain pending**.

## Ownership, deployed scope and actual checks

Root prepared/executed the bounded fixture and all AWS/application/CLI checks; session agent `finance_security_design_review` reviewed plan, corrected canonical principal, harness and saved results read-only, without AWS calls or independent test execution. Root applied the repository integrity-review skill. Model/reasoning/token statistics are not independently observable. No source/branch commit or push; owner publishes.

Only a dedicated Sydney fixture was created: four new IAMroles (two source, two runtime), one ObjectLock S3bucket, one KMSkey and one CloudFormationstack. Seven stack entries are the two runtime roles, two inline-policy resources, key, bucket and bucketpolicy. Source roles were bootstrapped separately with exact existing-admin trust and only their own target AssumeRole permission. All four roles have no attached managed policies, exactly one expected inline policy and3600smaximum session duration. Existing administrator role/policies were not modified. Exact names/ARNs and private profiles remain in ignored .local/aws-vault-live; public inventory is sanitized.

The current development role was test-only KMSadministrator and CloudFormation caller, with no service RoleARN. Official CFN caller-session fallback was reviewed. A new CREATE-only change set was compared against all seven template entries before execution, OnStackFailure DO_NOTHING; stack reached CREATE_COMPLETE with key lockout checking enabled. IAM/profile/admin source path correction and other failures are retained below. No billing/account upgrades, global role-manager changes, unrelated resource inventory/mutations, production records, signing private keys or database changes occurred.

Actual commands executed from the repository used the private controller modes `bootstrap`, `changeset`, `inspect`, `execute`, `status`; the acceptance harness modes `preflight`, `publish`, `conflicts`, `negatives`, `verifier-only`, `cli-read`, `verify`, `inventory`, plus scoped read-only role/policy inspection and an additional conditional same-key UUID test. [Controller source](control.py.txt), [final harness source](live_tests.py.txt), [sanitized command observations](provisioning-observations.json), [test observations](test-observations.json). Sources load private plan/profile inputs; they are review artifacts, not instructions to execute against another account. The extra header assertion was run separately; the earlier complete negative cohort preceded its insertion into the final harness, so no claim is made that the entire final harness passed end-to-end.

## Observed results

| Check | Actual observation |
| --- | --- |
| Real application publisher/verifier preflight | Both PASS: correct assumed-role/account, versioning/ObjectLock, public block, owner-enforced ownership, pinned KMS default/bucket keys off |
| SDK-backed retained publication | One public synthetic genesis receipt uploaded with explicit48h COMPLIANCE; exact returned version/body/SHA/checksum/KMS/retention readback PASS |
| Application retry/conflict | Identical retry returns same version; changed canonical bytes at same identity returns conflict; original still verifies. Changed signature fixture is deliberately unauthentic transport-negative data, not accepted trust history |
| Wrong-role boundary | Publisher profile rejected when used as verifier; wrong externalID and wrong source role assumption denied |
| Main negative cohort |17observed expected rejections:412conditional replay;403missing condition/encryption, governance, too-short date, outside prefix, verifier upload/delete/retention, publisher unversioned/version delete and shortening, admin exact-version delete/shortening, wrong externalID/source; nonexistentKMS returns KMS.NotFoundException. These establish the recorded rejections, not universal policy correctness |
| Publisher-profile absence | Fresh verifier process succeeds with publisher/source-publisher profile sections removed; same underlying account/operator remains, so this is dependency isolation, not independent custody |
| Different-client readback | AWSCLI verifier exact-version GET+retention matches original bytes, independently computed SHA256, service checksum, VersionID, SSEKMS ARN, BucketKeysfalse, COMPLIANCE and exact approved expiry |
| Final verification/inventory | SDK verification after negatives PASS; exact one original version, no delete markers. Same checks also ran immediately after each aborted unexpected-code assertion |

[Role inventory](role-inventory-summary.json), [admin permission simulation](admin-permission-simulation.json), [resource/expiry summary](sanitized-resource-inventory.json). Complete bucketpolicy was retrieved privately and pinned-key condition matches actual key ARN; IAMsimulation allows tested administrator delete/retention actions with Sydney/exact-object context. Policy/configuration inspection is separate evidence from behavioral enforcement.

## Failures and limits

[Failed expectations and corrections](failed-expectations.txt) preserve: first malformed pathless IAMprincipal; wrong read-only endpoint spelling; nonexistentKMS error mismatch; and same-key UUID conditional request returning412rather than the optional assertion's expected403. These are not silently converted into policy proofs. In particular neither KMS error case proves raw-header key-pin enforcement, and the final harness's additional strict header assertion remains unpassed. The Go adapter's configured fullARN and stored-key readback did pass. No different existing KMSkey was created/touched to test cross-key enforcement.

Administrator attempts were denied and actual retention reads COMPLIANCE; nativeCOMPLIANCE causation remains unisolated from every possible account/resource control. Do not claim independent certification or an isolated service-internals proof. Owner's same account and current administrator still control roles/KMS; separate administrator/host/recovery tests remain required. No secret/private-key disclosure, source truth/capture completeness, newest accepted-state anchoring or PostgreSQL backup/recovery follows from this fixture. Durable worker/API adoption is3.4; integrated recovery is3.5. Browser, load, restored backup, external security audit and real customer deployment were not run.

[Source fingerprints](source-hashes.json) verify56previous identified product/test/schema/module/template/helper files unchanged and identify private test sources copied here. [CLI binary hash](binary-hash.json) matches the earlier locally tested build. No production code change or new full runtime/DB regression-pass claim. Local parameter safeguards/syntax checks pass; actual cloud operations are the new execution evidence. Original raw AWS metadata remains private; public logs omit credentials, account/resource/session/request IDs.

## Retained resources and cleanup

One synthetic version is protected until **2026-12-05 07:50:38 UTC** (13:20:38 Asia/Kolkata). Expiry does not delete anything. Four roles, bucket, key and stack remain; key/bucket have Retain semantics. Private `.local/aws-vault-live/resource-inventory.json` and `CLEANUP.md` identify everything for later scoped owner-authorized cleanup. No deletion, key disable/scheduled deletion, background job or reminder was installed. KMS/storage/request charges can continue until cleanup; no total cost fabricated. [AWS KMS pricing](https://aws.amazon.com/kms/pricing/) lists customer-managed key storage USD1/month prorated hourly plus usage; S3/transfer/tax charges may also apply.

Independent custody/recovery remains a release gate; this same-account fixture does not complete Phase3.3 or Phase3. No organization/billing/account-global changes are authorized merely because tests succeeded.

## Later concurrent read-only check

Owner requested both sides at once; [parallel-check evidence](parallel/README.md) records initial shared-login429failure, then overlapping publisher preflight/verifier read PASS after sequential temporary role-session preparation. No new resource/upload/retention change. The cold-start issuer limitation remains; independent custody is not established.
