# Phase 3.1/3.2 completion contract

2026-12-02. Owner explicitly authorized completing3.1/3.2 and separately approved one cached PostgreSQL18 fixture through tests/retests. No live signing keys, network signer daemon, cloud account/retention selection or external publication. Root owns integration, reader DB boundary, CLI and final execution; disjoint specialists own trust-state protocol and signer key/journal packages; independent review precedes acceptance. Preserve root-v2/event-v1/checkpoint-v2/receipt-v1 bytes and migrations001–003.

## Required outcome and non-goals

3.1: canonical checkpoint digest/full accepted-state and keyring formats, signed count/root/head/receipt coupling, explicit trusted fingerprint/digest continuity, monotonic checkpoint cycles with idle freshness, atomic local CAS reference implementation and negative vectors/tests.3.2: separate one-shot signer executable, private/public key validation, externally pinned policy, planned rotation/retirement/revocation/recovery rules, deterministic retry journal, restricted read-only PostgreSQL snapshot, private-key filesystem separation tests. Operator-only key commands have no HTTP routes. The API receives no signer key or signing capability.

Protected independent custody is3.3; durable leases/queue completion/status/API adoption is3.4; integrated outage recovery is3.5. Local fsync/CAS is a reference adapter, not independent storage or protection from the same host administrator. New signer output must say locally signed/pending custody. Existing legacy checkpoint/serve paths remain explicitly legacy until3.4 service integration; do not claim they enforce the new state contract. Per-head receipts never expire solely from age; required live checkpoint observations do.

## Shared interfaces and formats

New package `internal/truststate` (trust lane owns all files):

```go
const KeyringFormat = "auditproof-keyring-v1"
const Format = "auditproof-accepted-state-v1"
type Key struct { ID, PublicKey, Status string; FirstSequence, LastSequence int64 }
type Keyring struct { Format, Domain, TenantID string; Keys []Key }
type State struct {
 Format, Domain, TenantID, KeyringSHA256 string
 Keyring Keyring
 Receipt receipts.Cursor
 ReceiptKeySHA256 string
 Checkpoint auditproof.Checkpoint
 CheckpointSHA256, CheckpointKeySHA256 string
}
type Policy struct { Keyring Keyring; Now time.Time; MaxAge, MaxFutureSkew time.Duration }
func EncodeKeyring(Keyring)([]byte,error)
func DecodeKeyring([]byte)(Keyring,error)
func KeyringDigest(Keyring)(string,error)
func PublicKey(Keyring,string)(ed25519.PublicKey,error)
func ActiveKey(Keyring)(Key,error)
func ReceiptKey(Keyring,int64)(Key,error)
func Encode(State)([]byte,error)
func Decode([]byte)(State,error)
func Digest(State)(string,error)
func CheckpointDigest(auditproof.Checkpoint)(string,error)
func Bootstrap(receipts.Receipt,auditproof.Checkpoint,[]ledger.Event,Policy,string /*pinned genesis receipt SHA*/)(State,error)
func Advance(State,[]receipts.Receipt,auditproof.Checkpoint,[]ledger.Event,Policy)(State,error)
func VerifyLive(State,[]ledger.Event,Policy)error
func VerifyHistorical(State,[]ledger.Event,Keyring)error
func RecoverAdvance(State,[]receipts.Receipt,auditproof.Checkpoint,[]ledger.Event,Policy)(State,error)
```

JSON snake_case in listed struct order, mandatory fields retained, no whitespace/newline/omitempty, strict decode by re-encode equality; bytes bounded: keyring64KiB/16keys, state32KiB. PublicKey is canonical rawURL Ed25519 public32. Status active/retired/revoked. IDs safeUTF8<=128, unique; public key fingerprints unique. Key ranges ordered/contiguous starting0; one final active key with LastSequence0 meaning unbounded; older keys finiteLast>=First (or explicit empty First=Last+1) and retired/revoked. No key-ID reuse with changed bytes. ReceiptKey resolves eventsequence including signedgenesis0; new receipts require selected key active. Existing history may verify retired/revoked keys only inside recorded finite cutoffs. Checkpoint issuer is the active key independently of receipt-range activation, allowing idle rotation heartbeat. Public-key mapping/policy SHA is independently pinned; the artifact never supplies authority.

State binds actual canonical checkpoint SHA, checkpoint key fingerprint, receipt cursor digest/head/key fingerprint and keyring SHA at acceptance. A newly supplied independently pinned keyring may extend/retire old keys but old state fingerprints/ranges must still validate; absent/replaced historical keys fail. Never equate policy-file presence with independent trust. Cursor head equals checkpoint head; cursor sequence equals checkpoint RecordCount; checkpoint cycle Sequence>=1 is distinct. Merkle root and head must match actual verified prefix; full supplied ledger verified. Bootstrap only empty events, genesis receipt digest explicitly pinned, checkpoint cycle1/count0. All incoming checkpoint signatures/context/count/root/head/UTC-micro timestamp validated; fresh policy mandatory (MaxAge>0, skew>=0, Now explicit). Advancing current state verifies old signatures/history without requiring old freshness, then requires next fresh checkpoint to avoid deadlocking recovery. Checkpoint cycle exactly+1; IssuedAt cannot move backwards; count cannot regress. Idle cycle may advance with no new receipt; receipt cursor stays unchanged. Identical checkpoint digest/no additions is replay only after VerifyLive; equal sequence/different digest forks. Receipt additions contiguous, max1000, no skipped identities. Historical key replacement, authentic inconsistent root/count/head, stale/future trust and self-consistent prefix rewrite reject.

Cross-key receipt transition is explicit: trust lane may add `receipts.AdvanceWithPolicies(current,r,events,key,oldPolicy,newPolicy)` in NEW `internal/receipts/transition.go`; existing receipt.go unchanged. Both trusted contexts must share tenant/domain; validate original cursor under old policy and original history before adapting only key context for existing Advance. Keyring range/status/fingerprint validation in truststate authorizes the transition; no request-selected key. Identical replay must not permit key rebinding.

Local protected-state reference store belongs to signer lane below; trust package is pure. Canonical state bytes do not authenticate themselves. An independently retained expected state digest is mandatory for loading/CAS; a directory alone must not discover/declare latest accepted trust.

## Signer lane package and journal

New `internal/signer` (key/journal lane owns all files):

```go
func LoadKeyring(path,expectedSHA string)(truststate.Keyring,error)
func LoadPrivate(path string, expected ed25519.PublicKey)(ed25519.PrivateKey,error)
func GenerateKeyFiles(privatePath,publicPath string)error
// LocalStore is a local reference adapter. All mutable methods context-bounded.
type LocalStore struct { Dir string }
func (LocalStore) Load(expectedSHA string)(truststate.State,error)
func (LocalStore) Initialize(context.Context,truststate.State)error
func (LocalStore) CompareAndSwap(context.Context,string,truststate.State)error
// Reservation is stable across interrupted/retried one-shot signing.
type Result struct { Format, PreviousStateSHA256 string; Receipts []receipts.Receipt; State truststate.State }
func (LocalStore) CommitResult(context.Context,string,Result)error
func (LocalStore) Result(expectedPreviousSHA, independentlyPinnedPolicySHA string)(Result,error)
func (LocalStore) Historical(expectedStateSHA string)(truststate.State,error)
func EncodeResult(Result)([]byte,error)
func DecodeResult([]byte)(Result,error)
```

LoadKeyring bounded strict canonical+expectedSHA. Private file regular/non-symlink, <=128bytes,0600 or0400 (no group/world/execute), rawURL private64 optional singleLF, canonical bytes and seed→public-half consistency; exact externally pinned public match. Reject file-swap/symlink where feasible with nofollow/stat checks. File ownership/admin threat explicit. Key generation no overwrite, private0600/public0644, crypto/rand; partial failures cannot clobber originals and must be reported. Actual keygen only synthetic fixtures in this task; no operator live keys generated.

LocalStore directory0700, no symlink paths, immutable state objects keyed by SHA, fixed current pointer written atomically only after object fsync; directory fsync. Cross-process file lock with context cancellation; Unix adapter supported explicitly (other OS fails unsupported). Expected SHA Load/CAS mandatory; changed/equal conflicting states reject. Immutable Result keyed by (previous state SHA, independently pinned policy SHA) is fsynced before CAS; stores exact canonical receipts+state bytes. CommitResult validates PreviousSHA, nextState digest and receipts/checkpoint coupling structurally, compares existing exact bytes before any update, and CAS. If result persisted then pointer CAS crashes, retry reads same result and completes CAS; if pointer already next digest, exact retry succeeds. Any equal previous-state/policy identity with differing result is a conflict. No silently replaced receipt/timestamp/key on retry. Recovery test interruption after result publication/before pointer update uses injected failure or explicit precreated valid result; host power-loss guarantee not claimed. Journal is not WORM/independent retention. No network or database in this package.

## Root signer command/read-only boundary

New `cmd/auditproof-signer` binary with operator one-shot modes `genesis`, `bootstrap`, `sign`, `keygen`. Separate build target; no socket/HTTP service. Public keyring/policy SHA, tenant, private key path, journal path and expected state SHA are flags; DSN only AUDITPROOF_SIGNER_DATABASE_URL. No private key or database credentials in request body/log/output; errors sanitized. `genesis` deterministically emits signedgenesis and digest for operator pinning; bootstrap checks explicit pinnedgenesis and actual empty readonly DB. `sign` first reads stable Result(expectedPreviousSHA, independentlyPinnedPolicySHA) for retries, validates it against pinned policy/history and requested immutable context, and completes exact journal CAS; otherwise signs next event receipt or idle checkpoint. Checkpoint IssuedAt is explicit RFC3339Nano flag required/stable per operation; verify bounded freshness against actual Now (defaults60s maxage/5s skew); no fresh clock/key reselection on retries. One new event receipt per one-shot call. Receipt target is current cursor sequence+1 if available, not arbitrary browser input. Output machine-readable Result plus its digest and explicit locally_signed_pending_custody status.

Root adds `ledger.NewReader` refusing app/SECURITY DEFINER execute/admin/mutation roles and requiring auditproof_reader membership. Bounded consistent ReadOnly RepeatableRead snapshot <=10000events/16MiB semantic text, context deadline30s. Signer uses this only; no queue/history mutations or job-completion claims. API binary/config has no new private-key import/path; separate deployment instructions provide distinct OS identities/mounts. Existing Compose remains legacy/draft until3.4, not new signer deployment proof.

## Acceptance before implementation

Independent literal keyring/state/checkpoint digest vectors; positive bootstrap/event/idle/rotation/replay; authentic signed inconsistent count/root/head/context, forks/rollback, missing/malformed/stale/future trust, changed public mapping, revoked signer and truncated/rehashed history. Local state/journal no-clobber/CAS/concurrent writer/cancel/restart retry and permission/symlink/key mismatch/partial failure tests. Actual standalone signer process against restricted realPG role; app-role refusal and no accepted history/work mutation; synthetic private-key unreadability from a separate low-privilege identity in approved fixture where feasible. Keygen/import/retire/revoke/recovery tested with synthetic keys only. Full formatting/vet/race/build/helpers/modules, realPG and independent final review identify sources/results/skips. Do not label3.1/3.2 complete if any mandatory case remains unverified; no local test passes3.3/3.4/3.5.

Design-review correction before implementation: State embeds the exact prior Keyring immediately after KeyringSHA256, not just its digest. Validate both. Policy evolution retains every prior key mapping/FirstSequence/finite cutoff; no removal, replacement, reactivation or revoked→unrevoked transition. One new active key may follow the old active key; its FirstSequence=current accepted receipt sequence+1 and the old cutoff equals that accepted receipt sequence. The old active key becomes retired/revoked; previously retired keys may become revoked without moving cutoffs. Drain/complete existing signer journal requests before installing rotation policy; pending old-policy result is never silently re-signed. This avoids claiming unobservable historical policy continuity from a SHA alone. Result format is auditproof-signer-result-v1; missing journal/state returns os.ErrNotExist (errors.Is) or an exported ErrMissing sentinel.

Recovery/lifecycle refinements from independent design review:

- Historical journal recovery uses RecoverAdvance with the same signatures/context/history/fingerprints/continuity checks as Advance but without live freshness. It is called only for already persisted immutable results. Complete exact CAS and report Live=false if stale; only a new fresh checkpoint operation can restore live state. Never refresh a timestamp inside the same journal identity.
- A retired/revoked key may have an empty receipt range First=Last+1 (Last>=0), representing a checkpoint-only key rotated before its first new event. Ranges remain array-ordered/contiguous, including such empty entries. Historical checkpoint issuer is validated against the embedded accepted keyring/fingerprint, not a receipt event range; this enables repeated idle rotation/revocation without inventing receipts.
- Journal identity is now (previousStateSHA, independently pinned policySHA), an explicit policy epoch. Result takes both mandatory digests; filenames preserve both. Emergency replacement policy can quarantine an old unaccepted pending result, preserve it immutably, and create a new-policy result only if CAS current still equals the independently expected prior state. No fallback to revoked policy or old-context artifact. Old receipt beyond the revoked key cutoff fails new-policy verification. If old result already advanced current, refuse expected-old signing and require explicit operator reconciliation with independent evidence; never roll the pointer back. This unresolved external recovery decision belongs to3.3/3.5, while the safe refusal is tested here.
- Historical(expectedSHA) reads a digest-verified immutable state version for exact retry after CAS; it does not discover latest or assert custody. Initial keyring/state generation remains operator-controlled and only synthetic test instances are created in this task.

Final execution/acceptance2026-12-02: 3.1/3.2 pass within the explicit local-reference scope; [observed evidence](evidence/phase3/2026-12-02/trust-signer/README.md) and [operator guide](SIGNER_OPERATIONS.md). Independent source review has no remaining blocker. Full shared-fixture tests serialize packages (-p1) because their negative tests change cluster roles; internal concurrent/process tests remain enabled. NewReader also pins session_user to the original resolved connection username, not only current/session equality. Production freshness is reevaluated after I/O/CAS. Docker blueprint private directories0700/narrowGoCOPY and runtime exclusions corrected; image build/deployed API mounts remain unverified. Actual Linux signer UID access and compiled binary/PG tests pass; no independent custody or API/queue adoption follows.
