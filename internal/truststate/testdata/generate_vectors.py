"""Independent protocol fixtures: public RFC8032 TEST1 key, SYNTHETIC ONLY."""
import base64,hashlib,json,pathlib,struct,subprocess,tempfile
ROOT=pathlib.Path(__file__).resolve().parent
SEED=bytes.fromhex('9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60')
PUB=bytes.fromhex('d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a')
def raw(b):return base64.urlsafe_b64encode(b).rstrip(b'=').decode()
def canon(v):return json.dumps(v,ensure_ascii=False,separators=(',',':')).encode()
def digest(b):return hashlib.sha256(b).hexdigest()
def frame(values):return b''.join(struct.pack('>I',len(x.encode()))+x.encode() for x in values)
ring=dict(format='auditproof-keyring-v1',domain='auditproof-events-v1:tenant-a',tenant_id='tenant-a',keys=[dict(id='synthetic-rfc8032-test1',public_key=raw(PUB),status='active',first_sequence=0,last_sequence=0)])
genesis=json.loads((ROOT/'../../receipts/testdata/genesis.json').read_bytes())
meta=dict(provenance='Python stdlib JSON/framing/SHA256; OpenSSL Ed25519; public RFC8032 section7.1 TEST1 synthetic seed',vectors={})
def save(name,obj):
 b=canon(obj);(ROOT/(name+'.json')).write_bytes(b);meta['vectors'][name]=digest(b);return digest(b)
ring_sha=save('keyring',ring)
with tempfile.TemporaryDirectory(prefix='auditproof-trust-vector-') as temp:
 td=pathlib.Path(temp);key=td/'synthetic.der';key.write_bytes(bytes.fromhex('302e020100300506032b657004220420')+SEED)
 for cycle in (1,2):
  stamp='2026-12-02T00:00:0'+str(cycle-1)+'Z'
  cp=dict(domain=ring['domain'],tenant_id=ring['tenant_id'],sequence=cycle,head_hash='',merkle_root=digest(b''),record_count=0,issued_at=stamp,key_id=ring['keys'][0]['id'])
  signed=frame(['auditproof-checkpoint-v2',cp['domain'],cp['tenant_id'],str(cycle),'',cp['merkle_root'],'0',stamp[:-1]+'.000000Z',cp['key_id']])
  (td/'payload').write_bytes(signed)
  subprocess.run(['/opt/homebrew/bin/openssl','pkeyutl','-sign','-rawin','-inkey',str(key),'-keyform','DER','-in',str(td/'payload'),'-out',str(td/'signature')],check=True)
  cp['signature']=raw((td/'signature').read_bytes());cp_sha=save('checkpoint'+str(cycle),cp)
  (ROOT/('checkpoint'+str(cycle)+'.signing.hex')).write_text(signed.hex()+'\n')
  state=dict(format='auditproof-accepted-state-v1',domain=ring['domain'],tenant_id=ring['tenant_id'],keyring_sha256=ring_sha,keyring=ring,receipt=dict(format='auditproof-receipt-cursor-v1',domain=ring['domain'],tenant_id=ring['tenant_id'],key_id=cp['key_id'],sequence=0,receipt_sha256=digest(canon(genesis)),head_hash=''),receipt_key_sha256=digest(PUB),checkpoint=cp,checkpoint_sha256=cp_sha,checkpoint_key_sha256=digest(PUB))
  save('state'+str(cycle),state)
(ROOT/'vectors.json').write_text(json.dumps(meta,indent=2)+'\n')
print(json.dumps(meta,indent=2))
