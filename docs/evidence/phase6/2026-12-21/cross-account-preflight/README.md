# Cross-account read-only preflight —2026-12-21

Owner configured `auditproof-custodian` after browser login in its selected Mumbai region and renewed `auditproof-dev` in Sydney, then requested continuation. Root made12 read-only AWS calls:10 succeeded,2 denied. No roles, policies, buckets, keys, retained objects, account settings, services or containers were created/changed. No commit/push.

## Observed

- Both profiles authenticate to different accounts; original profile matches the previously recorded fixture account. Both current callers are assumed roles. Their role metadata is readable, neither has an attached permissions boundary, and both have AWS-managed AdministratorAccess attached with no inline policies. This is identity-policy metadata, not proof of unrestricted effective permissions.
- DescribeOrganization succeeds in both accounts and confirms **different organizations**. Actual account/organization IDs, caller ARNs, policy metadata and emails remain in ignored private evidence only.
- The custodian profile cannot GetBucketVersioning on the original Sydney fixture (AccessDenied). The denial cause is not isolated: missing grants, regional and organization controls can all matter. This is not proof of independent administration or an attributed resource-policy denial.
- The custodian caller cannot ListRoots (AccessDeniedException); the effective inherited resource-control policy was not retrieved.

[Identity/role checks](status.json), [organization comparison](organization-status.json), [policy-inspection limitation](guardrail-status.json).

## Design constraint and next decision

AWS [managed project policies](https://docs.aws.amazon.com/accounts/latest/reference/scps-and-rcps-for-projects.html) document an external-organization deny covering S3/KMS/STS for project resources. Given the observed different organizations and project UI, this is an expected blocker to the intended cross-organization role-assumption path, **not a verified finding that this exact deny caused the observed request failure**. IAM AdministratorAccess cannot override an applicable explicit deny. Direct effective-policy confirmation remains necessary.

Before provisioning locked storage, choose either a same-organization/different-account development test, or have the custodian organization administrator establish a supported cross-organization arrangement. Neither arrangement alone proves independent human administration. Account activation is a separate consequential decision: AWS [advanced-feature documentation](https://docs.aws.amazon.com/accounts/latest/reference/activate-advanced-features.html) describes upgrade/organization/billing changes. No activation is proposed as an automatic fix and no guardrail is bypassed.

Once the boundary is resolved, prepare exact roles/principals, bucket/key/region and bounded synthetic retention/test scope for separate cloud-mutation authorization. Original22 retained versions/limits are not extended by this preflight. Independent custody/recovery, key-pin/retention attribution and cold-start acceptance remain open; no new runtime/security acceptance is claimed.
