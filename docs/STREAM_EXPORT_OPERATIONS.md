# Retained streaming evidence

Slice2 adds an explicit retained-evidence transport. The existing JSON download remains the default. Financial/report evidence bundles and runtime ingestion/history limits are unchanged. [Contract](STREAM_EXPORT_CONTRACT.md).

## Download and verify

Use an authorized evidence-export credential and the configured HTTPS origin. For example, with operator-provided environment values:

```sh
curl --fail --header "Authorization: Bearer $AUDITPROOF_READER_TOKEN" \
  "$AUDITPROOF_ORIGIN/api/export?format=stream-v1" \
  --output retained.ndjson

auditproof verify-retained --format=stream-v1 \
  --bundle retained.ndjson --tenant YOUR_TENANT \
  --keyring trusted-keyring.json --policy-sha YOUR_INDEPENDENT_POLICY_SHA256 \
  --min-sequence YOUR_INDEPENDENT_MINIMUM_CHECKPOINT_CYCLE
```

Obtain the tenant, keyring digest and minimum cycle independently of the downloaded bundle. Do not put real credentials in Git, shell history shared with others, or evidence logs. HTTP200 or a downloaded file alone is not verified success: a failed export can be a partial NDJSON file with no trailer. Use the verifier and require its successful exit. Retry a failed download into a new/truncated output file; do not concatenate exports.

The stream includes only the pinned signed prefix. Later commits may be absent. Successful verification establishes historical captured evidence under the supplied trust policy; it does not establish latest state, independent custody, source truth/completeness, financial correctness or business approval. Report/financial workflow verification continues using its dedicated original bundles and CLIs.

## Limits and integration

Default stream limit10000events/64MiB encoded bytes, maximum line512KiB, default total30s and two export slots. Each page reads at most64events and closes its query before network writes. Each write/flush uses a deadline at most5s and no later than the total deadline. Extra export requests receive503 with Retry-After. Hosts wrapping ResponseWriter must preserve ResponseController deadline/flush capabilities (normally through Unwrap); unsupported deadlines refuse streaming.

Embedding hosts can set `httpapi.Config.StreamExport` (MaxEvents, MaxBytes, Timeout, Concurrency). Explicit configuration must be positive; hard safety ceilings are1million events/1GiB,2minutes and four slots. These are transport ceilings, not tested throughput/capacity promises. Serve CLI currently uses defaults. Existing full-history preflight still enforces operational10000events/16MiB.

Offline stream verification optionally accepts `--max-events` and `--max-bytes`, bounded by the same format safety ceilings. These flags are stream-only. Files must be regular, readable, within the byte budget and outside symlinked paths; descriptor/path identity is checked before and after verification. Default JSON verification keeps its previous8MiB limit and needs no new flags.

The format is exact compact typed NDJSON with LF endings. Do not pretty-print, reorder fields, change numeric spelling, rewrite stored Data object order or normalize line endings. Those transformations may invalidate framing/digests or committed event bytes. Unknown formats/fields, duplicate keys, damaged/truncated/trailing records and policy mismatches are rejected.

## Coverage limits

Recorded verification covers deterministic protocol/CLI negatives, real PostgreSQL signed ingestion/publication/export, concurrent append exclusion, report-event byte preservation, bounded page use and HTTP/1 transport/reuse. Net.Pipe simulates a blocked writer. HTTP/2, a real prolonged slow-client experiment, heap/RSS benchmarks, million-event workloads, independent cloud custody and full production readiness require separate evidence.
