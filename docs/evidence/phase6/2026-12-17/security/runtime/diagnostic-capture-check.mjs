// Run from repository root; exercise the actual diagnostic block with a lost CDP channel.
import {readFileSync,writeFileSync,mkdtempSync,rmSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import assert from 'node:assert/strict';
const source=readFileSync(process.argv[2]||'scripts/verify_financial_ui_browser.mjs','utf8');
const start=source.lastIndexOf('} finally {')+'} finally {'.length;
const end=source.indexOf("  writeFileSync(join(out,'chrome-stderr.txt')",start);
assert(start>10&&end>start,'actual diagnostic block found');
const capture=new (Object.getPrototypeOf(async function(){}).constructor)('evaluate','send','passed','writeFileSync','join','out','checks','responses','exceptions',source.slice(start,end));
const out=mkdtempSync(join(tmpdir(),'auditproof-diagnostic-regression-'));
try {
  const checks=[{probe:'synthetic',passed:true}],responses=[{path:'/api/synthetic',status:201}];
  await capture(async()=>{throw Error('synthetic unavailable CDP')},async()=>{throw Error('unexpected screenshot')},false,writeFileSync,join,out,checks,responses,[]);
  const observed=JSON.parse(readFileSync(join(out,'financial-probes.json'),'utf8'));
  assert.deepEqual(observed.checks,checks);assert.deepEqual(observed.responses,responses);
  assert.equal(observed.state,null);assert.match(observed.diagnosticError,/synthetic unavailable CDP/);
  console.log('PASS: collected observations survive unavailable CDP; temporary artifacts removed.');
} finally {rmSync(out,{recursive:true,force:true});}
