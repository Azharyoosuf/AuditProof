# Local signer reference adapter

The package loads bounded, independently digest-pinned public keyrings and
canonical rawURL Ed25519 private64 files (one optional LF). Private files must
be regular, have mode0600 or0400, match their seed-derived public half and match
an externally selected public key. Key creation never replaces existing names;
if public creation fails after private creation, the error explicitly reports
that partial result. Tests generate synthetic temporary keys only.

The local store requires an exact mode0700 directory and rejects symlink path
components. Current Darwin/Linux implementations additionally open files with
O_NOFOLLOW and compare descriptor/path identity. Other OS adapters fail as
unsupported. Existing parent directories must be present. An account controlling
parent directories can still race ancestor renames; host administrators and the
signer account can replace or destroy local artifacts. These checks are not an
OS sandbox or independent custody guarantee.

`state-<digest>.json` objects are immutable exact canonical bytes. `current` is a
lowercase SHA256 plus LF. Loading requires the independently retained expected
state digest; `Historical` loads only that exact immutable object and makes no
latest/current claim. Mutations serialize with a cross-process flock acquired
through a context-cancellable bounded polling loop. Local filesystem write/fsync
system calls themselves cannot be interrupted by Go context cancellation.

`result-<previous-state-digest>-<keyring-digest>.json` reserves exact receipt and
next-state bytes. Publication writes/fsyncs a temporary file, hard-links without
replacement, and fsyncs the directory. Only after result publication does CAS
publish/fsync the state object and atomically rename/fsync `current`. Exact
retries retain receipt bytes, signatures, checkpoint timestamps and key context.
A result persisted before pointer update can be recovered after restart. A new
independently pinned policy uses a separate reservation identity, retaining the
old unaccepted context; only one context can advance a particular old current
pointer. There is no fallback across policy contexts. Direct CAS honors a
reservation already present in its selected policy context.

The store validates canonical shapes, context/sequence progression and
receipt/checkpoint coupling. It has no database snapshot or trusted current
policy/history verification capability: callers must perform full truststate
verification, including emergency revocation and stale-result recovery, before
calling it. The local result journal is not WORM or independently retained.
Tests cover simulated interruption after result publication, filesystem errors,
process locking/cancellation and concurrent CAS; they do not establish host
power-loss durability, independent recovery, custody, signer deployment identity
separation or latest-state freshness.
