# Synthetic reconciliation acceptance inputs

Design fixtures, prepared 2026-12-01. All parties, IDs and amounts are fictitious. These files specify desired behaviour; they have not been processed by an implemented financial engine or browser workflow.

Use [invoices.csv](invoices.csv) and [payments.csv](payments.csv) as the two complete selected snapshots. Run configuration: tenant `synthetic-finance`, INR, `invoice_from=2026-01-01`, `invoice_to=2026-02-01`, `payments_before=2026-02-01`, rules `invoice-payment-v1`. Data row ordinals exclude headers and begin at 1. Files have 14 invoice rows and 17 payment rows.

Literal oracles: [expected_invoices.csv](expected_invoices.csv), [expected_payments.csv](expected_payments.csv). Every original row appears once in each corresponding oracle; blank amounts mean excluded from authoritative in-scope totals, not zero-valued originals. Unallocated/unmatched/duplicate/ambiguous/excluded amounts remain visible separately. See [isolated additional cases](FINANCIAL_CASES.csv) for grammar/max/replay/conflict acceptance requirements; these descriptions are not full HTTP request fixtures.

Expected eligible obligation total: **100030 paise**. Applied payment total: **46030 paise**. Net variance: **54000 paise**. Positive per-invoice variances total 56000 paise; overpayment is 2000 paise, reported separately so netting does not hide it. These are invoice-cohort results, not a company balance or bank statement reconciliation. Duplicate invoice rows and the out-of-period invoice are not included in the obligation total.

The source files are plain CSV, not canonical signed manifest/hash vectors. Those vectors and fixture-to-implementation tests must be produced/reviewed before accepting the relevant code. No security/recovery/performance claim follows from checking these fixture files.

Observed design checks: a local Python CSV/Decimal check passed row-coverage, literal amount/variance and sum consistency; [fixture-check.json](fixture-check.json) records input/oracle hashes and result. Two read-only internal reviewers also inspected these examples and found their expected arithmetic/classifications consistent. Neither this check nor those reviews ran a financial engine, HTTP endpoint, database, browser, restore or security scanner.
