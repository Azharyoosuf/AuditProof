# `auditproof`

The root cryptographic package remains reusable and standard-library-only. The standalone Go/PostgreSQL application adds database and AWS adapters. Its retained publication/API path is described in [publication operations](docs/PUBLICATION_OPERATIONS.md); current implementation status and verification limits are in [project state](docs/PROJECT_STATE.md).

`auditproof` is a zero-dependency Go (`1.25.0+`) cryptographic package using **100% Go standard library imports only**. It implements tamper-evident hash chains, strict RFC 6962 Merkle trees, sealed monthly epoch verification, Ed25519 external checkpoints, and PostgreSQL immutability guard DDL generators.

## Design Highlights

- **Zero External Dependencies**: Imports only Go standard library packages (`crypto/ed25519`, `crypto/rand`, `crypto/sha256`, `encoding/base64`, `encoding/binary`, `encoding/hex`, `errors`, `fmt`, `io`, `strconv`, `strings`, `time`, `bytes`).
- **Canonical v2 Hash Chaining (`chain.go`)**:
  - Length-prefixed (`uint32` big-endian) SHA-256 inputs eliminate delimiter-injection collisions (`["a|b", "c"]` != `["a", "b|c"]`).
  - UTC microsecond truncation (`NormalizeTimestampUTC`, `FormatTimestampUTC`) ensures exact round-trip parity between Go `time.Time` and PostgreSQL `timestamptz`.
  - Anti-downgrade verification (`VerifyChain`) supports legacy `v1 -> v2` transitions while rejecting any `v2 -> v1` downgrade with `DOWNGRADE_DETECTED`.
- **Strict RFC 6962 Merkle Trees (`merkle.go`)**:
  - Domain-separated leaves (`0x00 || data`) and internal nodes (`0x01 || left || right`).
  - No trailing odd-leaf duplication (`k = largestPowerOf2LessThan(n)` split so `[A, B, C]` != `[A, B, C, C]`).
  - Full inclusion proof generation (`GenerateInclusionProof`) and verification (`VerifyInclusionProof`).
- **Monthly Epoch Commitments (`epoch.go`)**:
  - `ComputeEpochHash` and `VerifyEpoch` bind tenant ID, year, month, previous epoch hash, RFC 6962 Merkle root, and record count under `EpochDomainSeparator`.
- **Ed25519 External Checkpoints (`checkpoint.go`)**:
  - `SignCheckpoint`, `VerifyCheckpoint`, and `VerifyChainWithCheckpoint` detect tail truncation and full-table wipes (`len(records) < cp.RecordCount`) as well as head forks.
- **PostgreSQL Immutability Guards (`sql_guards.go`)**:
  - `AdvisoryLockKey` produces positive 63-bit keys for `SELECT pg_advisory_xact_lock($1)`.
  - `PostgresAppendOnlyTriggerSQL` and `PostgresSettledFreezeTriggerSQL` emit idempotent PL/pgSQL `BEFORE UPDATE OR DELETE` trigger DDL.

## Extracting to Standalone `github.com/azharyoosuf/auditproof`

Because every `.go` file (including `auditproof_test.go`) uses standard library imports only, this directory can be copied directly into a standalone module repository:

```sh
mkdir -p auditproof/testdata
cp go-backend/pkg/auditproof/*.go auditproof/
cp go-backend/pkg/auditproof/testdata/v2_golden_vectors.json auditproof/testdata/
cp go-backend/pkg/auditproof/README.md auditproof/
cd auditproof
go mod init github.com/azharyoosuf/auditproof
go test -race -v ./...
```
