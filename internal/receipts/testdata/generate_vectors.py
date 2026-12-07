"""Independent vectors; public RFC8032 test-1 seed, SYNTHETIC ONLY, never live keys."""
import base64, hashlib, json, pathlib, struct, subprocess, tempfile
ROOT=pathlib.Path(__file__).resolve().parent
OPENSSL='/opt/homebrew/bin/openssl'
SEED=bytes.fromhex('9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60')
PUBLIC='d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a'
def raw64(b): return base64.urlsafe_b64encode(b).rstrip(b'=').decode()
def canon(v): return json.dumps(v,ensure_ascii=False,separators=(',',':')).encode()
def frame(v):
    values=[v['format'],v['domain'],v['tenant_id'],str(v['event_sequence']),str(v['record_count']),v['event_id'],v['head_hash'],v['previous_receipt_sha256'],v['key_id']]
    return b''.join(struct.pack('>I',len(x.encode()))+x.encode() for x in values)
meta={'public_key_hex':PUBLIC,'seed_provenance':'RFC8032 section 7.1 TEST 1, public synthetic test key only','vectors':{}}
prev=''
with tempfile.TemporaryDirectory(prefix='auditproof-receipt-vector-') as td:
    td=pathlib.Path(td); key=td/'synthetic.der'; key.write_bytes(bytes.fromhex('302e020100300506032b657004220420')+SEED)
    for n in [0,1]:
        payload=dict(format='auditproof-head-receipt-v1',domain='auditproof-events-v1:tenant-a',tenant_id='tenant-a',event_sequence=n,record_count=n,event_id='event-1' if n else '',head_hash='v2:'+raw64(bytes(range(32))) if n else '',previous_receipt_sha256=prev,key_id='synthetic-rfc8032-test1')
        framed=frame(payload); inp=td/'payload.bin'; sig=td/'signature.bin';inp.write_bytes(framed)
        subprocess.run([OPENSSL,'pkeyutl','-sign','-rawin','-inkey',str(key),'-keyform','DER','-in',str(inp),'-out',str(sig)],check=True)
        signature=sig.read_bytes(); envelope=canon(dict(payload=payload,signature=raw64(signature)));prev=hashlib.sha256(envelope).hexdigest()
        name='genesis' if n==0 else 'head1';(ROOT/(name+'.json')).write_bytes(envelope);(ROOT/(name+'.signing.hex')).write_text(framed.hex()+'\n')
        meta['vectors'][name]={'sha256':prev,'signature_hex':signature.hex()}
(ROOT/'vectors.json').write_text(json.dumps(meta,indent=2)+'\n')
print(json.dumps(meta,indent=2))
