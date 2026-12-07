# Independent accepted-state vectors

These are public synthetic protocol fixtures, not deployment keys or independent
trust pins. The key is the public RFC8032 section7.1 TEST1 seed. The retained
Python standard-library generator constructs ordered compact UTF8 JSON and
uint32 big-endian checkpoint-v2 framing, invokes existing OpenSSL Ed25519, and
computes SHA256 independently of the application's Go encoding/signing helpers.
Temporary synthetic DER material is removed. No network or key installation is
used. Genesis receipt bytes are the separately retained receipt-v1 literal.

Frozen keyring, cycle1 genesis checkpoint/state and cycle2 idle checkpoint/state
include exact bytes and lowercase SHA256 in vectors.json; checkpoint signing
frames are retained as hexadecimal. Go tests read these files without deriving
expected bytes through production code. Protocol tests separately construct real
v2 event histories, authentic signed inconsistent commitments, key retirement/
revocation/empty-range rotations, stale journal recovery and strict decoding.

State embeds its accepted keyring so future independently pinned policy changes
can preserve every historical key identity/fingerprint/range. A state digest must
itself be retained independently: canonical bytes and a local directory provide
no authority or protection from the same host administrator. RecoverAdvance
validates historical immutable results without making them live. No package
here implements independent custody, queue completion, database access or CSV
truth/reconciliation; these fixtures do not certify those later gates.
