# Isolated Git configuration in hook tests

December 29, 2026. This is a test-harness correction; application code, dependency versions, the production finish hook and the CI workflow remain unchanged. No container, listener, browser, cloud operation or global configuration change was needed.

## Failure and fix

The dependency update passed the hosted security gate. The same run then passed all24 Go packages and frontend tests, but five hook tests failed with the hook's explicit custom-filter refusal. Temporary test repositories inherited effective Git clean/process settings from the runner. Exact runner filter names were not retained in this output. The production guard behaved correctly; the fixture's assumption of a clean Git environment was false.

Test setup now removes inherited GIT_* environment variables, disables system/global configuration only inside that test environment, and selects a fixture-owned empty Git template. A registered cleanup restores the original process environment before the temporary directory is removed. No user/global Git file is edited. Production hook behavior is unchanged and still inspects effective Git configuration.

## Deterministic verification

A new subprocess regression runs the original clean-fixture test with temporary global and environment-level filters injected before setup. It fails before the correction on the intended filter refusal and passes afterward. A second test intentionally enables a temporary global executable filter around the unchanged production hook; the hook refuses it and the execution marker is absent. The existing local-filter, malformed-input, whitespace, symlink, resource-bound and protocol tests remain.

All12 focused tests pass. The full `make tooling-test vault-template-test` suite also passes with temporary ambient global clean/process and GIT_CONFIG_COUNT filters injected. These are real subprocess/configuration checks, not mocked success. [Observed commands/results](checks.json) and [source hashes](source-sha256.json) retain scope and the earlier hosted failure.

Independent application-security review found no blocking issue in the fixture-only change, cleanup order or nonexecution assertions. The reviewer inspected retained before/after results and the diff; it did not duplicate execution. No full local Go/database/browser run was repeated for this Python-only change. Previous application results remain source-specific historical evidence. The next hosted run must establish the new commit's outcome; local success alone does not establish green CI.

## Submission preflight

The [submission checklist](../../SUBMISSION.md) is refreshed against the current organizer page and read-only GitHub metadata. This is separate from production acceptance. Public access and a runnable release/live link remain publication items; no visibility change, release publication or form submission is authorized by this test fix. No secrets/private plans or additional screenshots were added.

The previous submission checklist is preserved byte-for-byte as submission-before.md. Resolve its old relative links against docs/evidence/SUBMISSION.md as recorded in [before-manifest.json](before-manifest.json).
