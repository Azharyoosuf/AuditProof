# Synthetic financial-evidence fixture

Generated locally from TestWriteSyntheticFixture using deterministic test-only Ed25519 seed0x44. These are fictitious invoice/payment/review assertions and synthetic storage references, not real S3 custody or production keys. No cloud operations or customer data are involved.

- Trusted tenant: synthetic-finance-evidence.
- Expected run:019b0000-0000-7000-8000-000000000003.
- Independent minimum checkpoint cycle:7 (six captured events).
- Public policy:keyring.json; SHA256 in policy.sha256.
- Expected due/applied/variance:1000/400/600paise.
- Approved:true; exception/unresolved counts:1/1, explicitly needs_information.

The CLI caller supplies expected tenant/run and independently pinned keyring/SHA/floor. This adjacent public test policy is a fixture convenience, not an example of independently authenticated policy distribution. Financial recomputation and historical signature verification do not establish latest state, live freshness, source truth, captured completeness or independent custody.

Optional regeneration uses an explicitly supplied private output directory through AUDITPROOF_FINANCIAL_FIXTURE_DIR and runs only TestWriteSyntheticFixture. Normal suites skip that generator; verification behavior is exercised by the other tests and actual CLI/integration gates.
