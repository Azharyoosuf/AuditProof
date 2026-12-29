# Named access and operator administration

Named credentials and live authorization originated in Phase4.1; its [contract](PHASE4_ACCESS_CONTRACT.md) and [evidence](evidence/phase4/2026-12-07/access/README.md) describe that historical scope. Financial handlers and explicit required-mode [built-in MFA](MFA_OPERATIONS.md) are now implemented separately. Start a new installation with [getting started](GETTING_STARTED.md). There is no public signup/password/SSO or external identity-provider service.

## Protected configuration

`auditproof serve --config <directory>` reads `auth.json` at startup and on every authenticated request. The directory must be private (0700); file0600 or0400, owned by the service UID or root with readable access, regular/nonsymlink. Ancestors must have trusted ownership and no unsafe group/world writes; trusted sticky temporary roots and known macOS system links are accommodated. No fallback to cached policy when the file is missing/malformed/unreadable. Runtime policy access should be mounted read-only; local administration writes the host configuration through a separate operator context. Actual deployment mount/UID isolation is a later gate, not proven by file permissions or absence of an admin HTTP endpoint.

The policy is trusted local operator configuration, not a second application data store. PostgreSQL remains the persistent audit/financial store. Back up policy with appropriate secret handling and protected signer/trust state. Restoring older policy can restore revoked grants; this phase has no independent policy-history/floor authority. Operator access to assignment/recovery remains a trust boundary.

## Provision a person

Use an already private configuration directory and an explicitly selected new token output file. Example placeholders must be replaced locally; never paste generated tokens into chat/logs/Git:

```sh
bin/auditproof identity add --policy /srv/auditproof/config/auth.json \
  --principal-id person-alice --tenant workspace-a --kind human \
  --roles preparer --token-file /srv/auditproof/operator/alice-token
```

The token file's containing directory must also be private/trusted; no directory is automatically made broadly accessible. Generated tokens are32randombytes/base64url, stored only in the selected new0600file; stdout contains identity metadata, never raw tokens/hashes. Distribute securely, then protect/remove the operator's delivery copy according to customer procedure. No overwrite or secret-on-commandline option exists. Human roles: preparer, reviewer, auditor; combine with comma separators when authorized. Principal ID is stable, globally unique within policy and bound to tenant/kind; names here are opaque identifiers, not proof of a real person. Do not allocate a new principal merely to evade maker/checker rules.

```sh
bin/auditproof identity list --policy /srv/auditproof/config/auth.json
bin/auditproof identity update --policy /srv/auditproof/config/auth.json \
  --principal-id person-alice --roles preparer,reviewer
bin/auditproof identity rotate --policy /srv/auditproof/config/auth.json \
  --principal-id person-alice --token-file /srv/auditproof/operator/alice-new-token
bin/auditproof identity revoke --policy /srv/auditproof/config/auth.json \
  --principal-id person-alice
```

Role changes affect the next authorization check for both existing cookies and bearer requests. Rotation rejects old bearer tokens/cookies; user logs in with the new token. Revoke retains a tombstone; add cannot reuse the ID, rotate/update cannot revive it or change tenant/kind. Restart is unnecessary for FilePolicy. A persistent0600lock serializes operator edits; it is an empty lock inode, not another datastore. Do not remove/replace it during an active edit. Policy edits are validated then written through synced temporary files/atomic replacement/directory sync. Policy and token delivery span files; if a sync reports error after replacement, inspect current metadata securely before retrying—never assume multi-file atomicity or discard the sole delivery token.

## Machines and legacy credentials

```sh
bin/auditproof identity add --policy /srv/auditproof/config/auth.json \
  --principal-id importer-a --tenant workspace-a --kind machine \
  --scopes finance:import,finance:run \
  --token-file /srv/auditproof/operator/importer-token
```

Machine allowlist: events:append, finance:import, finance:run, finance:schedule, finance:report. Every grant is explicit; no browser login/read/export/review/approval scope. The import/run/schedule/report handlers now exist; each enforces its own scope, current trust and business rules. Named human financial roles grant generic event reads, with evidence export only for reviewer/auditor. They do not grant direct generic append; financial service commands append their own versioned attributed evidence. Handlers use Server.AuthorizeNamed and enforce exact immutable-data/maker-checker contracts under transaction locks.

Existing init still creates legacy unnamed reader/writer bootstrap credentials for the generic reference mode. They have no namedfinancialauthority and are not silently upgraded to people. The dashboard labels them Legacy; operator must add named identities deliberately. Legacy same-token hash cannot be reused in another record. Static Config.Credentials embedding is supported but is a snapshot with no FilePolicy live reload; production serve selects FilePolicy explicitly.

## Browser sessions and limits

Same-origin login exchanges a credential for a random HttpOnly/SameSiteStrict cookie. HTTPS uses `__Host-auditproof_session`, Secure, Path=/ and no Domain; loopback HTTP uses `auditproof_session`. Configured origin selects the mode, never forwarded headers. HTTPS refuses the old unprefixed cookie; existing HTTPS sessions require re-login after upgrading. Secrets never enter browser storage. CSRF protects cookie mutations; bearer auth does not authorize a machine browser session. Fifteen-minute idle expiry follows successful cookie authentication and required CSRF checks; the eight-hour absolute lifetime never slides. Authenticated automated/background requests count as activity, not proof of human presence. Invalid CSRF does not renew idle activity; expiry/logout/cancellation cannot be undone by a delayed lookup. Bearer credentials have no session idle lifetime. global1000sessions and login10attempts/min per socketpeer (4096trackedpeers). Sessions/rate limits are process-local and ephemeral; restart logs browsers out. Policy revocation is shared through the file but there is no distributed session store or proxy IP trust. In MFA-required mode, durable challenge admission and credential/epoch checks supplement these process-local bounds.

Authorization uses current policy at request time. Scope changes affect server behavior immediately on subsequent checks; dashboard refresh also refreshes visible identity/scopes. In-flight requests can race later policy edits; future long-running acceptance handlers must recheck before accepting commands. No claim of atomicity across file policy updates and PostgreSQL commands. Missing trust still denies writes independently of authentication. Live revocation, CSRF and role tests do not replace production TLS/ingress/load, backup or independent security review.

December22: [hardening contract](PHASE6_SESSION_HARDENING.md) and [verification](evidence/phase6/2026-12-22/security/hardening/README.md). MFA remains owner-deferred; no ASVSLevel2 claim.


December23: owner superseded the earlier MFA deferral. [Built-in MFA operations](MFA_OPERATIONS.md) supersede token-only human login/API behavior only for installations explicitly enabled with the protected policy marker and matching configuration. Reference mode remains non-MFA. Implementation/pure checks are recorded; real PostgreSQL/WebAuthn/browser acceptance is pending. No complete ASVSLevel2 claim.


December23 runtime follow-up: [bounded MFA verification](evidence/phase6/2026-12-23/security/mfa-runtime/README.md) now observes actual enrollment/separate login, server-side missing-UV rejection, cookie/CSRF/origin handling and same-session operator reset200→401, with real SQL permission/concurrency/migration tests. All owned fixtures removed. HTTP-localhost virtual-Chrome is not production TLS/physical-device/Safari or full ASVS acceptance.
