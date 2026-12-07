# Receipt v1 independent literal vectors

These are synthetic protocol fixtures, not live keys or trusted deployment
artifacts. The seed is the publicly printed RFC8032 section7.1 TEST1 Ed25519
seed. Public key hex is recorded in vectors.json.

The retained Python standard-library generator frames the nine payload fields
as uint32 big-endian byte-length-prefixed UTF8 strings in contract order, uses
canonical decimal strings for the two counts, and constructs ASCII canonical
JSON. OpenSSL 4.1.0 at /opt/homebrew/bin/openssl independently signs the payload
using Ed25519 through pkeyutl -sign -rawin and a temporary PKCS8 DER synthetic
key. Python hashlib computes the signed-envelope SHA256. Temporary key material
is removed by TemporaryDirectory. No application Go framing, signing, encoding
or digest helper is used to generate expected values.

The Go tests read frozen JSON, signing.hex and vectors.json without regenerating
expectations. JSON has no terminating newline; hex files do. Genesis is exact
signed sequence0. Head1 links to that genesis digest and uses a synthetic v2
head composed of bytes0..31, so it tests receipt encoding/signatures/context,
not an actual audit chain. Separate tests build an actual three-event ledger
and exercise bootstrap/extension/replay and fail-closed history checks.

Authentic-invalid tests manually frame and sign payloads without production
Sign/SigningBytes validation. The receipt cursor is an explicitly supplied
trust precondition: these tests do not establish freshness, independent custody,
durable worker transitions, signer isolation, recovery or source truth. No
PostgreSQL fixture is required or started by these tests.
