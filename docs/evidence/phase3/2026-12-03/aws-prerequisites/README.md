# AWS read-only prerequisites — 2026-12-03

Owner configured a local AWS login and requested necessary testing. Root used the integrity-review skill. These are account-access observations after the earlier local adapter evidence; earlier statements of no AWS access remain historical. No subagent work, product code changes, provisioning, customer audit-data access, uploads, retention choice, commits or pushes occurred.

## Actual checks

- Earlier owner-requested CLI identity verification succeeded for the named development profile in Sydney. Its first sandbox call could not connect; approved network escalation succeeded. No account/session identifiers are copied into public evidence.
- AWS CloudFormation `validate-template` with `--template-body file://deploy/aws-vault.template.json` and regional official endpoint succeeded, reporting CAPABILITY_NAMED_IAM and13required parameters. This validates template syntax, not deployment semantics/effective IAM/service enforcement.
- IAM `get-role --role-name AccountFullAccessRole` with a query limited to RoleName/MaxSessionDuration succeeded. First explicit global IAM endpoint call incorrectly used Sydney signing and returned SignatureDoesNotMatch; retried with IAM global signing region us-east-1 and succeeded. This was a signing-context correction, not a permission grant. Role names do not establish effective rights or independent administrators.
- Actual pinned Go SDK LoadDefaultConfig + STS GetCallerIdentity succeeded with the local login profile and regional official endpoint. [Test source](sdk-auth-check.go.txt), [result](sdk-auth-result.txt). No credentials/account/session printed. This tests real credential-provider compatibility, not the vault's bucket preflight/read/write/lock behavior.
- Seven offline template safeguards pass again; [output](offline-template.txt). No server started.

[Sanitized actual AWS outputs, including failed first IAM request](aws-results.json), [tested-source hashes](source-hashes.json). AWS commands used explicit official endpoints, CLI connect5s/read15s and one attempt; local SDK identity call used20scontext/oneattempt. CLI profile login/SSO caches remain local and excluded from Git; raw account identity and tokens were not copied to evidence. Source code/module bytes unchanged; no full runtime/DB/browser/load/restore regression rerun claimed for this read-only account check.

## Remaining real acceptance

No dedicated bucket/KMSkey/publisher/verifier roles are configured for Auditproof. Existing unrelated resources were not inventoried. Account owner must authorize new billable resources and synthetic locked uploads and choose a retention interval. A short proposed test-only interval is minimum1/default2/maximum3days, explicit artifact retention about2days, subject to owner approval and AWS remaining-day validation; no duration was applied. Protected versions cannot be deleted/shortened before expiry. All existing resources stay outside test scope.

The infrastructure template also requires distinct existing publisher/verifier source-role ARNs and a suitable independent administrator/CloudFormation execution role. Current development login alone supplies none of that separation. Review/bootstrap dedicated identities without modifying existing unrelated roles before provisioning. New role names in one owner's account do not prove independent human/host administration. Same-account service testing can verify AWS behavior but cannot alone pass independent-custody/recovery acceptance.

After separately approved setup: actual adapter publisher/verifier preflight, synthetic conditional COMPLIANCE/SSE-KMS upload, exact-version independent expected SHA/retention readback, repeat/conflict handling, and approved attempts at overwrite/delete/shortening/out-of-prefix/verifier mutation. Real independence and recovery remain distinct checks. Never treat authentication/template syntax as complete3.3, anchored/latest history, regulatory compliance or source truth.
