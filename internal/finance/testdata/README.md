# Finance manifest v1 literal vectors

`source.json`, `run.json` and `review.json` contain exact UTF-8 bytes with no
terminating newline. `sha256.json` contains literal full-document and request
digests. `generate_vectors.py` constructed the objects and computed SHA-256
independently with Python's standard library, without invoking production Go
encoding or digest helpers. It is retained for provenance; Go tests read the
literal files and never regenerate their expected values. `source.csv` is the
literal original-byte fixture bound by the source digest.

Request framing is the ASCII bytes `auditproof-finance-request-v1`, one NUL byte,
then the canonical document with only its top-level generated `id` replaced by
the empty string. It retains principal and all semantic fields. Full-document
digests commit the stored ID. Canonical JSON uses the declared Go struct field
order, no whitespace, all keys retained, Go JSON escaping and decimal strings.
This is a versioned encoding, not an RFC 8785 assertion.

Rows and flags encode as `[]` when empty. Flags are supplied sorted, unique and
allowlisted; the encoder validates their order without sorting caller slices.
Invoice ambiguity/exclusion leaves all amount fields null. Payment applied
amount is positive for `applied` and exactly `"0"` otherwise; its due/variance
fields are always null. Review targets may be whole-run or a complete row pair;
dispositions reference a proposal and a decision, while proposals/notes carry
neither. Review reasons retain surrounding whitespace, reject blank text and
all Unicode control characters (including line breaks), and have a 2000 UTF-8
byte limit.

Original file storage is capped at 1 MiB; source manifests allow 1000 rows and
run manifests 2000 rows. Manifest storage is separately capped at 2 MiB.
These vectors validate supplied internal model claims and exact bytes, not CSV
ingestion, normalization-vs-original correspondence, reconciliation computation,
principal authentication, source truth, or whole-product FIN acceptance. Run
payment-source digest is a synthetic placeholder. Persistence must check
original bytes, selected-source row completeness and relationships separately.
