# Independent Python standard-library construction of literal v1 Go-compatible
# ASCII JSON vectors. No production Go encoders or hash helpers are invoked.
import json,hashlib,pathlib
p=pathlib.Path(__file__).resolve().parent
id=lambda n:f'00000000-0000-4000-8000-{n:012d}'
source=dict(format='auditproof-finance-source-v1',tenant_id='tenant-a',id=id(1),principal_id='preparer',source_type='invoice',parser_version='csv-v1',original_sha256=hashlib.sha256(b'invoice_id,party_id,invoice_date,amount,currency\nI1,P1,2026-01-01,1.00,INR\n').hexdigest(),rows=[dict(ordinal=1,invoice_id='I1',payment_id='',party_id='P1',date='2026-01-01',original_amount='1.00',amount_paise='100')])
b=lambda x:json.dumps(x,separators=(',',':'),ensure_ascii=False).encode()
run=dict(format='auditproof-finance-run-v1',tenant_id='tenant-a',id=id(3),principal_id='preparer',invoice_source_id=id(1),payment_source_id=id(2),invoice_manifest_sha256=hashlib.sha256(b(source)).hexdigest(),payment_manifest_sha256='a'*64,invoice_from='2026-01-01',invoice_to='2026-02-01',payments_before='2026-02-01',rule_version='invoice-payment-v1',rows=[dict(source_type='invoice',ordinal=1,status='partial',due_paise='100',applied_paise='30',variance_paise='70',flags=[]),dict(source_type='payment',ordinal=1,status='applied',due_paise=None,applied_paise='30',variance_paise=None,flags=['pre_invoice_payment'])])
review=dict(format='auditproof-finance-review-v1',tenant_id='tenant-a',id=id(4),principal_id='reviewer',run_id=id(3),previous_sha256='',kind='note',proposal_id='',source_type='',ordinal=0,decision='',reason='Difference remains visible.')
sums={}
for name,v in [('source',source),('run',run),('review',review)]:
 raw=b(v);(p/(name+'.json')).write_bytes(raw)
 v['id']='';sums[name]={'sha256':hashlib.sha256(raw).hexdigest(),'request_sha256':hashlib.sha256(b'auditproof-finance-request-v1\0'+b(v)).hexdigest()}
(p/'sha256.json').write_text(json.dumps(sums,indent=2)+'\n')
print(json.dumps(sums,indent=2))
