import {spawn} from 'node:child_process';
import {mkdtempSync,readFileSync,writeFileSync,rmSync,existsSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
const dir=process.argv[2], out='docs/evidence/phase4/2026-12-08/imports';
const {url}=JSON.parse(readFileSync(join(dir,'ready.json'),'utf8'));
const profile=mkdtempSync(join(tmpdir(),'auditproof-browser-'));
const chrome=spawn('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',['--headless','--remote-debugging-pipe','--no-first-run','--no-default-browser-check','--disable-background-networking','--disable-component-update','--disable-sync','--disable-breakpad','--metrics-recording-only','--use-mock-keychain',`--user-data-dir=${profile}`],{stdio:['ignore','ignore','pipe','pipe','pipe']});
let buffer='',sequence=0;const pending=new Map(),exceptions=[],responses=[],submitted=[];let stderr='';chrome.stderr.on('data',b=>{stderr+=b.toString()});
chrome.stdio[4].on('data',b=>{buffer+=b.toString();let i;while((i=buffer.indexOf('\0'))>=0){const raw=buffer.slice(0,i);buffer=buffer.slice(i+1);if(!raw)continue;const m=JSON.parse(raw);if(m.id){const p=pending.get(m.id);if(p){pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(new Error(JSON.stringify(m.error))):p.resolve(m.result)}}else if(m.method==='Runtime.exceptionThrown')exceptions.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text);else if(m.method==='Network.responseReceived'&&m.params.response.url.includes('/api/'))responses.push({path:new URL(m.params.response.url).pathname,status:m.params.response.status});else if(m.method==='Network.requestWillBeSent'&&m.params.request.method==='POST'&&m.params.request.url.endsWith('/api/events'))submitted.push(m.params.request.postData)}});
function send(method,params={},sessionId){return new Promise((resolve,reject)=>{const id=++sequence;pending.set(id,{resolve,reject,timer:setTimeout(()=>{pending.delete(id);reject(new Error('CDP timeout '+method))},45000)});chrome.stdio[3].write(JSON.stringify({id,method,params,...(sessionId?{sessionId}:{})})+'\0')})}
let passed=false;
try{
 const version=await send('Browser.getVersion');const target=await send('Target.createTarget',{url:'about:blank'});const attach=await send('Target.attachToTarget',{targetId:target.targetId,flatten:true});const session=attach.sessionId;
 await send('Page.enable',{},session);await send('Runtime.enable',{},session);await send('Network.enable',{},session);await send('Emulation.setDeviceMetricsOverride',{width:1440,height:1000,deviceScaleFactor:1,mobile:false},session);await send('Page.navigate',{url},session);
 const evaluate=async expression=>{const value=await send('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true},session);if(value.exceptionDetails)throw new Error(JSON.stringify(value.exceptionDetails));return value.result.value;};
 const common=`const wait=async(f,label)=>{for(let i=0;i<400;i++){if(f())return;await new Promise(r=>setTimeout(r,25));}throw new Error('browser wait: '+label)};const $=id=>document.getElementById(id);const assert=(ok,msg)=>{if(!ok)throw new Error(msg)};const login=token=>{$('token').value=token;$('login-form').querySelector('button[type=submit]').click()};`;
 const result=await evaluate(`(async()=>{${common}
 await wait(()=>$('token')&&document.readyState==='complete','load');await new Promise(r=>setTimeout(r,100));
 login('phase41-preparer');await wait(()=>$('tenant-label').textContent.includes('alice')&&$('record-count').textContent==='1','preparer');
 const who=await fetch('/api/session').then(r=>r.json());
 const csv='invoice_id,party_id,invoice_date,amount,currency\\nINV-1,CUSTOMER-1,2026-12-08,10.25,INR\\n';
 const upload=async(csrf,extra=false)=>{const form=new FormData();form.append('file',new Blob([csv],{type:'text/csv'}),'invoice.csv');form.append('source_type','invoice');form.append('request_id','browser-upload');if(extra)form.append('tenant_id','forged');return fetch('/api/finance/imports',{method:'POST',headers:csrf?{'X-CSRF-Token':csrf}:{},body:form})};
 assert((await upload('')).status===403,'missing CSRF denied');assert((await upload(who.csrf_token,true)).status===400,'tenant override denied');
 const res=await upload(who.csrf_token);assert(res.status===201,'stage accepted');const stage=await res.json();assert(stage.preview.valid&&stage.preview.total_paise==='1025'&&stage.preview.row_count===1,'exact preview');assert(stage.id[14]==='7','uuidv7 stage');
 const preview=await fetch('/api/finance/imports/'+stage.id);assert(preview.status===200,'owner preview');
 assert((await fetch('/api/status').then(r=>r.json())).record_count===1,'stage not accepted history');
 const finalize=()=>fetch('/api/finance/imports/'+stage.id+'/finalize',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF-Token':who.csrf_token},body:JSON.stringify({request_id:'browser-finalize',expected_manifest_sha256:stage.manifest_sha256})});
 const accepted=await finalize();assert(accepted.status===201,'finalize201');const commit=await accepted.json();assert(commit.status==='committed'&&commit.publication_status==='not_checked','honest status');assert((await finalize()).status===200,'retry200');
 const data=await fetch('/api/finance/datasets/'+commit.id).then(r=>r.json());assert(data.manifest.principal_id==='alice'&&data.manifest.rows[0].amount_paise==='1025','canonical accepted data');assert(!('original' in data),'no raw download');
 $('refresh').click();await wait(()=>$('record-count').textContent==='2','accepted history refresh');
 assert(!document.cookie.includes('auditproof_session')&&localStorage.length===0&&sessionStorage.length===0,'secret storage');
 $('logout').click();await wait(()=>$('tenant-label').textContent==='Not connected','logout');
 login('phase41-reviewer');await wait(()=>$('tenant-label').textContent.includes('bob'),'reviewer');const reviewer=await fetch('/api/session').then(r=>r.json());assert((await upload(reviewer.csrf_token)).status===403,'reviewer cannot import');assert((await fetch('/api/finance/datasets/'+commit.id)).status===200,'reviewer canonical read');
 return {passed:true,formDataUpload:true,previewExactPaise:true,noDraftEvent:true,uuidv7:true,finalizeAndRetry:true,canonicalSourceRead:true,csrfAndTenantOverrideDenied:true,reviewerCannotImport:true,cookieHttpOnly:true,noBrowserStorage:true};})()`);
 const screenshot=await send('Page.captureScreenshot',{format:'png'},session);writeFileSync(join(out,'browser-desktop.png'),Buffer.from(screenshot.data,'base64'));
 if(exceptions.length)throw new Error('runtime exceptions: '+exceptions.join(';'));
 writeFileSync(join(out,'browser.json'),JSON.stringify({version:version.product,result,logout:true,consoleRuntimeExceptions:exceptions,apiResponses:responses,submittedEventBodies:submitted},null,2)+'\n');passed=true;console.log('Actual Chrome import FormData/cookie/API flows passed');
}finally{
 writeFileSync(join(out,'browser-stderr.txt'),stderr);for(const p of pending.values()){clearTimeout(p.timer);p.reject(new Error('browser closing'))}pending.clear();chrome.kill();await new Promise(resolve=>{chrome.once('exit',resolve);setTimeout(resolve,2000)});rmSync(profile,{recursive:true,force:true});writeFileSync(join(dir,'done'),passed?'PASS\n':'FAIL\n');
}
