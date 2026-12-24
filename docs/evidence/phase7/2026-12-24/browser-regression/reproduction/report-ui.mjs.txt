import {spawn} from 'node:child_process';
import {mkdtempSync, readFileSync, writeFileSync, rmSync, existsSync} from 'node:fs';
import {join} from 'node:path';
import assert from 'node:assert/strict';

const [markers, out] = process.argv.slice(2);
const fixture = JSON.parse(readFileSync(join(markers, 'ready.json'), 'utf8'));
const {url}=fixture;
const extended=fixture.mode==='phase55';
const profile = mkdtempSync(join(markers, 'chrome-profile-'));
const chrome = spawn(process.env.AUDITPROOF_CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', [
  '--headless', '--remote-debugging-address=127.0.0.1', '--remote-debugging-port=0',
  '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
  '--disable-component-update', '--disable-sync', '--disable-breakpad',
  '--metrics-recording-only', '--use-mock-keychain', `--user-data-dir=${profile}`,
], {stdio: ['ignore', 'ignore', 'pipe']});
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
const pending = new Map(), exceptions = [], responses = [], requests = [], inputs = [], checks = [], reportPayloads = [], reportResults = [];
const scheduleResults=[], tickResults=[];
const nativeInput=[];
let stderr = '', sequence = 0, socket, passed = false, session, dropReport = false, intercepted = false, failStatus = false;
chrome.stderr.on('data', bytes => {stderr += bytes.toString();});
function send(method, params = {}, sessionId = session) {
  return new Promise((resolve, reject) => {
    const id = ++sequence;
    pending.set(id, {resolve, reject, timer: setTimeout(() => {
      pending.delete(id); reject(new Error(`CDP timeout: ${method}`));
    }, 15000)});
    socket.send(JSON.stringify({id, method, params, ...(sessionId ? {sessionId} : {})}));
  });
}
async function evaluate(expression) {
  const result = await send('Runtime.evaluate', {expression, awaitPromise: true, returnByValue: true});
  if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
  return result.result.value;
}
async function until(expression, label) {
  for (let n = 0; n < 400; n++) {
    if (await evaluate(expression)) return;
    await pause(25);
  }
  throw new Error(`Timed out: ${label}; DOM: ${await evaluate('document.body.innerText')}`);
}
async function click(selector) {
  await until(`(() => {const e=document.querySelector(${JSON.stringify(selector)});return Boolean(e&&!e.disabled&&!e.hidden&&e.getBoundingClientRect().width&&e.getBoundingClientRect().height)})()`, `visible enabled control ${selector}`);
  await evaluate(`document.querySelector(${JSON.stringify(selector)}).scrollIntoView({block:'center',behavior:'instant'})`);
  const readiness = `async()=>{const e=document.querySelector(${JSON.stringify(selector)});if(!e||e.disabled||e.hidden||e.closest('[aria-busy="true"]'))return null;const a=e.getBoundingClientRect();await new Promise(requestAnimationFrame);await new Promise(requestAnimationFrame);const r=e.getBoundingClientRect(),x=r.x+r.width/2,y=r.y+r.height/2,h=document.elementFromPoint(x,y);return !e.disabled&&!e.hidden&&!e.closest('[aria-busy="true"]')&&r.width>0&&r.height>0&&Math.abs(r.x-a.x)<0.5&&Math.abs(r.y-a.y)<0.5&&Math.abs(r.width-a.width)<0.5&&Math.abs(r.height-a.height)<0.5&&x>=0&&y>=0&&x<innerWidth&&y<innerHeight&&(h===e||e.contains(h))?{x,y}:null}`;
  let point;
  await until(`(${readiness})().then(p=>Boolean(p))`, `stable unobstructed idle control ${selector}`);
  point=await evaluate(`(${readiness})()`);
  assert(point, `native click point remains ready ${selector}`);
  const before=await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)}),f=e.form;return {active:document.activeElement?.id,form:f?.id,busy:f?.getAttribute('aria-busy'),valid:f?[...f.elements].every(c=>!c.willValidate||c.validity.valid):null,invalid:f?[...f.elements].filter(c=>c.willValidate&&!c.validity.valid).map(c=>({id:c.id,message:c.validationMessage})):[]}})()`);
  nativeInput.push({selector,point,before});
  await send('Input.dispatchMouseEvent', {type:'mouseMoved',...point});
  await send('Input.dispatchMouseEvent', {type: 'mousePressed', button: 'left', clickCount: 1, ...point});
  await send('Input.dispatchMouseEvent', {type: 'mouseReleased', button: 'left', clickCount: 1, ...point});
  nativeInput.at(-1).after=await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});return {active:document.activeElement?.id,busy:e.form?.getAttribute('aria-busy'),disabled:e.disabled}})()`);
}
async function type(selector, value) {
  await click(selector);
  assert(await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(selector)})`), `typing focus ${selector}`);
  await send('Input.dispatchKeyEvent', {type: 'keyDown', key: 'a', code: 'KeyA', modifiers: 4, commands:['selectAll']});
  await send('Input.dispatchKeyEvent', {type: 'keyUp', key: 'a', code: 'KeyA', modifiers: 4});
  assert(await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});return e.selectionStart===0&&e.selectionEnd===e.value.length})()`), `select all existing text ${selector}`);
  if(value==='') {
    await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Backspace',code:'Backspace',windowsVirtualKeyCode:8});
    await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Backspace',code:'Backspace',windowsVirtualKeyCode:8});
  } else await send('Input.insertText', {text: value});
  const actual=await evaluate(`document.querySelector(${JSON.stringify(selector)}).value`);
  if(selector!=='#token')inputs.push({selector,expected:value,actual});
  assert.equal(actual,value,`typed input value ${selector}`);
}
async function select(selector, value) {
  // Equivalent to a browser automation selectOption operation. Native macOS
  // popup keyboard routing is not established by this driver.
  await click(selector);
  await send('Input.dispatchKeyEvent', {type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await send('Input.dispatchKeyEvent', {type:'keyUp',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await evaluate(`(() => {const e=document.querySelector(${JSON.stringify(selector)});const o=Array.from(e.options).find(o=>o.value===${JSON.stringify(value)}&&!o.disabled);if(!o)throw Error('Missing enabled select option');e.value=o.value;e.dispatchEvent(new Event('input',{bubbles:true}));e.dispatchEvent(new Event('change',{bubbles:true}));})()`);
  assert.equal(await evaluate(`document.querySelector(${JSON.stringify(selector)}).value`),value);
}
async function dateText(selector,value) {
 // Existing harness date entry deliberately uses text ISO input; native date
 // segments and popup keyboard routing belong to the separate acceptance lane.
 await evaluate(`document.querySelector(${JSON.stringify(selector)}).type='text'`);
 await type(selector,value);
}
async function marker(request,ack) {
 writeFileSync(join(markers,request),'requested\n');
 for(let n=0;!existsSync(join(markers,ack));n++){if(n>1000)throw Error(`policy marker timeout: ${ack}`);await pause(25);}
}

async function login(role) {
 await until(`!document.querySelector('#connection').hidden`,'login visible');
 await type('#token',`synthetic-report-ui-${role}`);await click('#login-form button[type=submit]');
 await until(`!document.querySelector('#logout').hidden`,'authenticated');await click('[data-view="reports"]');
}
async function logout() {
 await click('#logout');await until(`!document.querySelector('#connection').hidden`,'logout');
 assert(await evaluate(`['#report-id','#capture-id','#report-reason','#report-export-id','#report-run-id'].every(s=>!document.querySelector(s).value)&&!document.querySelector('#report-result').textContent.trim()`),'sensitive report state cleared');
}
async function loadCapture(id) {await type('#capture-id',id);await click('#reports-load');await until(`!document.querySelector('#report-create').disabled`,'capture history ready');}
async function issue() {
 const before=reportResults.length;
 await click('#report-create');await until(`!document.querySelector('#report-create').disabled`,'report command settled');
 for(let n=0;reportResults.length===before&&n<200;n++)await pause(25);
 assert(reportResults.length>before,'real report API result recorded');
 const r=reportResults.at(-1);assert(r.report?.id);return r;
}
async function download(selector,format,file) {
 await select(selector==='report'?'#report-export-format':'#run-export-format',format);
 const button=selector==='report'?'#report-export':'#run-export';
 await until(`(()=>{const e=document.querySelector(${JSON.stringify(button)});return !e.disabled&&e.closest('form').getAttribute('aria-busy')==='false'})()`,'export form idle');
 for(let step=0;step<20&&!await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(button)})`);step++) {
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});
  await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});
 }
 assert(await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(button)})`),'native export submit focus');
 const n=await evaluate('window.__reportDownloads.length');
 await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Enter',code:'Enter',windowsVirtualKeyCode:13,nativeVirtualKeyCode:13,text:'\r',unmodifiedText:'\r'});
 await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Enter',code:'Enter',windowsVirtualKeyCode:13,nativeVirtualKeyCode:13});
 await until(`window.__reportDownloads.length>${n}`,'raw Blob download');
 const data=await evaluate(`(async()=>{const d=window.__reportDownloads[${n}];const bytes=new Uint8Array(await d.blob.arrayBuffer());let binary='';for(const b of bytes)binary+=String.fromCharCode(b);return {name:d.name,base64:btoa(binary),type:d.blob.type};})()`);
 assert.match(data.name,new RegExp(`^[a-z-]*[0-9a-f]{8}-[0-9a-f-]{27}\\.${format}$`),'safe deterministic UUID filename');
 const bytes=Buffer.from(data.base64,'base64');assert(bytes.length>0);
 writeFileSync(join(markers,file),bytes);writeFileSync(join(out,file),bytes);
 return {name:data.name,bytes:bytes.length,type:data.type};
}
try {
 for(let n=0;!existsSync(join(profile,'DevToolsActivePort'));n++) {if(n>200||chrome.exitCode!==null)throw Error('Installed Chrome startup failed');await pause(25);}
 const [port,path]=readFileSync(join(profile,'DevToolsActivePort'),'utf8').trim().split('\n');
 socket=new WebSocket(`ws://127.0.0.1:${port}${path}`);
 await new Promise((resolve,reject)=>{socket.addEventListener('open',resolve,{once:true});socket.addEventListener('error',reject,{once:true});});
 socket.addEventListener('message',event=>{
  const m=JSON.parse(event.data);
  if(m.id){const p=pending.get(m.id);if(p){pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(Error(JSON.stringify(m.error))):p.resolve(m.result);}return;}
  if(m.method==='Network.requestWillBeSent'&&m.params.request.url.startsWith(url+'/api/'))requests.push({path:new URL(m.params.request.url).pathname,method:m.params.request.method});
  if(m.method==='Runtime.exceptionThrown')exceptions.push(m.params.exceptionDetails.text);
  if(m.method==='Network.requestWillBeSent'&&m.params.request.url===url+'/api/finance/reports'&&m.params.request.method==='POST')reportPayloads.push(m.params.request.postData);
  if(m.method==='Network.responseReceived'&&m.params.response.url.includes('/api/'))responses.push({path:new URL(m.params.response.url).pathname,status:m.params.response.status});
  if(m.method==='Fetch.requestPaused') {
   const p=m.params;
   (async()=>{
    const path=new URL(p.request.url).pathname;
    if(p.request.method==='POST'&&p.responseStatusCode===201&&path==='/api/finance/schedules') {
     const body=await send('Fetch.getResponseBody',{requestId:p.requestId});scheduleResults.push(JSON.parse(body.base64Encoded?Buffer.from(body.body,'base64').toString():body.body));
    }
    if(p.request.method==='POST'&&p.responseStatusCode===200&&(path==='/api/finance/reports/issue-due'||/^\/api\/finance\/schedules\/[^/]+\/capture$/.test(path))) {
     const body=await send('Fetch.getResponseBody',{requestId:p.requestId});tickResults.push({path,payload:JSON.parse(p.request.postData),value:JSON.parse(body.base64Encoded?Buffer.from(body.body,'base64').toString():body.body)});
    }
    if(p.request.url===url+'/api/finance/reports'&&p.request.method==='POST'&&[200,201].includes(p.responseStatusCode)) {
     const body=await send('Fetch.getResponseBody',{requestId:p.requestId});reportResults.push(JSON.parse(body.base64Encoded?Buffer.from(body.body,'base64').toString():body.body));
     if(dropReport&&p.responseStatusCode===201){dropReport=false;intercepted=true;await send('Fetch.failRequest',{requestId:p.requestId,errorReason:'Failed'});return;}
    }
    if(failStatus&&p.request.url===url+'/api/status'){failStatus=false;await send('Fetch.failRequest',{requestId:p.requestId,errorReason:'Failed'});return;}
    await send('Fetch.continueRequest',{requestId:p.requestId});
   })().catch(e=>exceptions.push(String(e)));
  }
 });
 const version=await send('Browser.getVersion');
 const target=await send('Target.createTarget',{url:'about:blank'});session=(await send('Target.attachToTarget',{targetId:target.targetId,flatten:true})).sessionId;
 for(const domain of ['Page','Runtime','Network','DOM'])await send(`${domain}.enable`);
 await send('Emulation.setDeviceMetricsOverride',{width:1440,height:1000,deviceScaleFactor:1,mobile:false});
 await send('Page.navigate',{url});await until(`document.readyState==='complete'&&!!document.querySelector('#schedule-form')`,'actual report assets');
 await evaluate(`(()=>{window.__scheduleInteraction=[];for(const type of ['click','submit','invalid'])document.querySelector('#schedule-form').addEventListener(type,e=>window.__scheduleInteraction.push({type,target:e.target.id,trusted:e.isTrusted,validityProbe:Boolean(window.__scheduleValidityProbe),active:document.activeElement?.id,busy:document.querySelector('#schedule-form').getAttribute('aria-busy'),time:performance.now()}),true)})()`);
 // Capture the actual Blob bytes passed to the download anchor. This asserts
 // browser download construction; it deliberately makes no OS-save claim.
 await evaluate(`(()=>{window.__reportDownloads=[];window.__reportURLs=new Map();const create=URL.createObjectURL.bind(URL),revoke=URL.revokeObjectURL.bind(URL);URL.createObjectURL=b=>{const u=create(b);window.__reportURLs.set(u,b);return u};URL.revokeObjectURL=u=>{window.__reportURLs.delete(u);revoke(u)};document.addEventListener('click',e=>{const a=e.target.closest('a[download]');if(a&&window.__reportURLs.has(a.href)){window.__reportDownloads.push({name:a.download,blob:window.__reportURLs.get(a.href)});e.preventDefault()}},true)})()`);
 await send('Fetch.enable',{patterns:[{urlPattern:'*/api/finance/reports',requestStage:'Response'},{urlPattern:'*/api/status',requestStage:'Response'},...(extended?[{urlPattern:'*/api/finance/schedules*',requestStage:'Response'},{urlPattern:'*/api/finance/reports/issue-due',requestStage:'Response'}]:[])]});
 await login('reviewer');await click('#schedules-load');
 await until(`document.querySelector('#schedules-result').textContent.includes(${JSON.stringify(fixture.schedule)})`,'schedule list actual array');
 await select('#schedule-kind','week');await type('#schedule-timezone','UTC');
 await dateText('#schedule-first-from',fixture.future_from);await click('#schedule-create');
 await until(`!!document.querySelector('#schedule-id').value&&document.querySelector('#schedule-id').value!==${JSON.stringify(fixture.schedule)}`,'future schedule registration');
 const future=await evaluate(`document.querySelector('#schedule-id').value`);assert.match(future,/^[0-9a-f-]{36}$/);
 await click('#capture-tick');await until(`!document.querySelector('#capture-tick').disabled`,'preclose empty tick settled');
 assert(responses.some(r=>r.path===`/api/finance/schedules/${future}/capture`&&r.status===200),'preclose UI tick reached real API');
 if(extended) {
  assert.equal(scheduleResults.at(-1).schedule.id,future);assert.equal(scheduleResults.at(-1).schedule.kind,'week');
  assert.deepEqual(tickResults.at(-1).value,[],'future week capture tick is empty');
  const ids=[future];
  for(const kind of ['30_day','year']) {
   await select('#schedule-kind',kind);
   await dateText('#schedule-anchor',kind==='30_day'?fixture.future_from:'');
   await dateText('#schedule-first-from',kind==='year'?fixture.year_from:fixture.future_from);
   const before=scheduleResults.length;
   await click('#schedule-create');await until(`!document.querySelector('#schedule-create').disabled`,'additional schedule registered');
   for(let n=0;scheduleResults.length===before&&n<200;n++)await pause(25);
   assert.equal(scheduleResults.length,before+1,'real schedule registration201 captured');
   const result=scheduleResults.at(-1),id=await evaluate(`document.querySelector('#schedule-id').value`);
   assert.match(id,/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
   assert.equal(result.schedule.id,id);assert.equal(result.schedule.kind,kind);assert.equal(result.replay,false);
   assert.equal(result.schedule.first_from,kind==='year'?fixture.year_from:fixture.future_from);
   assert.equal(result.schedule.anchor,kind==='30_day'?fixture.future_from:'');assert(!ids.includes(id));ids.push(id);
   const ticks=tickResults.length;
   await click('#capture-tick');await until(`!document.querySelector('#capture-tick').disabled`,'additional future capture tick settled');
   assert.equal(tickResults.length,ticks+1);assert.equal(tickResults.at(-1).path,`/api/finance/schedules/${id}/capture`);assert.deepEqual(tickResults.at(-1).value,[]);
  }
  checks.push('real week/30_day/year registration201 typed IDs and empty future capture ticks; DOM selectOption and text ISO dates');
 }
 await type('#schedule-id',fixture.schedule);await click('#captures-load');
 await until(`document.querySelector('#captures-result').textContent.includes(${JSON.stringify(fixture.zero_capture)})`,'capture history');
 assert(requests.some(r=>r.path===`/api/finance/schedules/${fixture.schedule}/captures`&&r.method==='GET'),'historical schedule capture request used typed ID');
 await loadCapture(fixture.missing_capture);const missing=await issue();
 assert.equal(missing.report.summary,null);assert.equal(missing.report.status,'missing_input');
 await until(`document.querySelector('#report-result').textContent.toLowerCase().includes('unavailable')`,'missing summary visibly unavailable');
 await type('#report-id',missing.report.id);await click('#report-load');
 await until(`document.querySelector('#report-result').textContent.includes(${JSON.stringify(missing.report.id)})`,'known missing report lookup');
 await loadCapture(fixture.zero_capture);dropReport=true;
 const before=reportPayloads.length;await click('#report-create');
 await until(`!document.querySelector('#report-create').disabled`,'ambiguous committed issuance retry');
 assert(intercepted,'actual committed response interrupted');
 const initial=await issue();
 assert.equal(reportPayloads[before],reportPayloads[before+1],'ambiguous issuance preserves exact frozen command');
 assert.equal(initial.report.version,1);assert.equal(initial.report.summary.due_paise,'0');
 await until(`document.querySelector('#report-result').textContent.includes('0.00 INR')`,'valid empty summary rendered as zero');
 await select('#report-mode','amend');await type('#report-previous-sha256',initial.manifest_sha256);await type('#report-reason','=explicit fresh-input amendment');
 const amendment=await issue();assert.equal(amendment.report.version,2);assert.equal(amendment.report.previous_sha256,initial.manifest_sha256);
 assert.equal(amendment.report.previous_id,initial.report.id);
 if(extended) {
  assert.equal(await evaluate(`document.querySelector('#issue-limit').value`),'1','issue-due default limit1');const ticks=tickResults.length;
  await click('#issue-tick');await until(`!document.querySelector('#issue-tick').disabled`,'issue-due tick settled');
  assert.equal(tickResults.length,ticks+1);assert.equal(tickResults.at(-1).path,'/api/finance/reports/issue-due');
  assert.deepEqual(tickResults.at(-1).payload,{limit:1});assert.deepEqual(tickResults.at(-1).value,[],'all captures already issued, tick creates no report');
  checks.push('actual issue-due limit1 empty advancing tick; durable counts establish no additional event');
 }
 await click('#reports-load');await until(`document.querySelector('#reports-history').textContent.includes(${JSON.stringify(initial.report.id)})&&document.querySelector('#reports-history').textContent.includes(${JSON.stringify(amendment.report.id)})`,'both immutable report versions');
 await type('#report-export-id',amendment.report.id);
 const n=await evaluate('window.__reportDownloads.length');await click('#report-export');
 await until(`!document.querySelector('#report-export').disabled`,'pending export settled');
 assert(responses.some(r=>r.path.endsWith(`/${amendment.report.id}/export`)&&r.status===409),'pending export actual 409');
 assert.equal(await evaluate('window.__reportDownloads.length'),n,'pending export creates no file');
 checks.push('real schedule/list/capture controls; preclose empty tick; missing and zero reports; exact ambiguous replay; explicit amendment and history; pending export409');
 writeFileSync(join(markers,'report-ids.json'),JSON.stringify({missing:missing.report.id,initial:initial.report.id,amendment:amendment.report.id}));
 writeFileSync(join(markers,'publish'),'publish\n');
 for(let n=0;!existsSync(join(markers,'published'));n++){if(n>1000)throw Error('publication handshake timeout');await pause(25);}
 await click('#report-status-refresh');await until(`!document.querySelector('#report-status-refresh').disabled`,'published status refresh');
 const goodStatus=await evaluate(`document.querySelector('#reports-ledger-status').textContent`);assert(goodStatus.trim(),'actual ledger status displayed');
 failStatus=true;await click('#report-status-refresh');await until(`!document.querySelector('#report-status-refresh').disabled&&document.querySelector('#reports-ledger-status').textContent!==${JSON.stringify(goodStatus)}`,'failed status replaces prior state');
 assert(await evaluate(`document.querySelector('#reports-ledger-status').textContent.toLowerCase().match(/unavailable|failed|error|stale|could not/)`),'status failure visibly unavailable');
 await click('#report-status-refresh');await until(`!document.querySelector('#report-status-refresh').disabled`,'status recovers explicitly');
 if(extended) {
  await type('#report-export-id',amendment.report.id);
  const downloadsBefore=await evaluate('window.__reportDownloads.length');
  const requestsBefore=requests.filter(r=>r.path.endsWith(`/${amendment.report.id}/export`)).length;
  await marker('revoke-reviewer-export','reviewer-export-revoked');
  // The visible old grant is exercised; its fresh GET /api/session must apply
  // current policy before the export request can be sent.
  await click('#report-export');
  await until(`document.querySelector('#report-export-form').hidden`,'fresh session removes revoked export grant');
  assert.equal(await evaluate('window.__reportDownloads.length'),downloadsBefore,'revoked grant produces no Blob/download');
  assert.equal(requests.filter(r=>r.path.endsWith(`/${amendment.report.id}/export`)).length,requestsBefore,'fresh policy prevents UI export request');
  const denied=await evaluate(`(async()=>{const r=await fetch('/api/finance/reports/'+${JSON.stringify(amendment.report.id)}+'/export',{credentials:'same-origin',cache:'no-store'});return r.status})()`);
  assert.equal(denied,403,'same authenticated cookie export also denied by server policy');
  await marker('restore-reviewer-export','reviewer-export-restored');
  await click('#report-status-refresh');await until(`!document.querySelector('#report-export-form').hidden&&!document.querySelector('#report-status-refresh').disabled`,'explicit session refresh restores reviewer export grant');
  checks.push('live policy reviewer→preparer: fresh session hides export, no UI request/download; direct authenticated403; explicit refresh restores reviewer grant');
 }
 const measurements=[];
 for(const width of [390,768,1440]) {
  await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:width<800});await pause(50);
  const measure=await evaluate(`({width:innerWidth,scroll:document.documentElement.scrollWidth,tables:[...document.querySelectorAll('#view-reports .table-scroll')].filter(e=>e.getBoundingClientRect().width).map(e=>{e.scrollLeft=120;const accessible=e.scrollWidth<=e.clientWidth||e.scrollLeft>0;e.scrollLeft=0;return {client:e.clientWidth,scroll:e.scrollWidth,accessible}})})`);
  measurements.push(measure);writeFileSync(join(out,'layout-progress.json'),JSON.stringify(measurements,null,2)+'\n');
  writeFileSync(join(out,`reports-${width}.png`),Buffer.from((await send('Page.captureScreenshot',{format:'png'})).data,'base64'));
  assert.equal(measure.width,width);assert(measure.scroll<=width,`viewport overflow at ${width}`);assert(measure.tables.every(t=>t.accessible),'tables internally scroll');
 }
 await logout();await login('preparer');
 assert(await evaluate(`['#schedule-create','#capture-tick','#report-create','#issue-tick'].every(s=>{const e=document.querySelector(s);return e.disabled||e.hidden||!e.getBoundingClientRect().width})`),'preparer cannot issue reviewer reports');
 await logout();await login('auditor');await type('#report-id',initial.report.id);await click('#report-load');
 await until(`document.querySelector('#report-result').textContent.includes(${JSON.stringify(initial.report.id)})`,'auditor reads historical original');
 assert(await evaluate(`['#schedule-create','#capture-tick','#report-create','#issue-tick'].every(s=>{const e=document.querySelector(s);return e.disabled||e.hidden||!e.getBoundingClientRect().width})`),'auditor mutation controls disabled');
 await type('#report-export-id',amendment.report.id);
 const downloads=[];downloads.push(await download('report','json','report.json'));downloads.push(await download('report','csv','report.csv'));
 await type('#report-run-id',fixture.run);downloads.push(await download('run','json','run.json'));downloads.push(await download('run','csv','run.csv'));
 assert(await evaluate(`localStorage.length===0&&sessionStorage.length===0&&!location.href.includes('synthetic-')`),'no credentials or data in storage/URL');
 assert.equal(await evaluate('window.__reportURLs.size'),0,'object URLs revoked');
 await logout();assert.equal(exceptions.length,0,'no uncaught runtime exceptions');
 checks.push('published retained report/run raw Blob JSON/CSV; failure replaces status; historical original; auditor/preparer grants; 390/768/1440 screenshots and internal scroll; storage empty; object URLs revoked');
 writeFileSync(join(out,'report-browser.json'),JSON.stringify({browser:version.product,mode:fixture.mode||'phase54',checks,measurements,downloads,requests,responses,inputs,scheduleResults,tickResults,consoleRuntimeExceptions:exceptions,limits:['Synthetic historical captures are fixture setup, not browser scheduling or clock manipulation.','Select uses DOM selectOption input/change; date controls use text ISO entry.','Blob interception proves constructed bytes, not OS save-dialog behavior.','No full accessibility audit or deployment-independent custody claim.'],passed:true},null,2)+'\n');
 passed=true;console.log('Actual Chrome report UI journeys passed');
} catch(error) {
 const failure={error:String(error),stack:error.stack,requests,responses,inputs,consoleRuntimeExceptions:exceptions};
 if(socket?.readyState===WebSocket.OPEN&&session) {
  try {failure.page=await evaluate(`({url:location.href,body:document.body.innerText,active:document.activeElement?.id,inputs:[...document.querySelectorAll('#view-reports input,#view-reports select,#view-reports textarea')].map(e=>({id:e.id,value:e.value,disabled:e.disabled}))})`);}catch(e){failure.diagnosticError=String(e);}
  try {writeFileSync(join(out,'failure.png'),Buffer.from((await send('Page.captureScreenshot',{format:'png'})).data,'base64'));}catch(e){failure.screenshotError=String(e);}
 }
 writeFileSync(join(out,'failure.json'),JSON.stringify(failure,null,2)+'\n');
 throw error;
} finally {
 if(socket?.readyState===WebSocket.OPEN&&session) {
  try {writeFileSync(join(out,'native-input.json'),JSON.stringify({nativeInput,scheduleInteraction:await evaluate('window.__scheduleInteraction||[]'),scheduleForm:await evaluate(`(()=>{const f=document.querySelector('#schedule-form');window.__scheduleValidityProbe=true;return f?{busy:f.getAttribute('aria-busy'),valid:f.checkValidity(),invalid:[...f.elements].filter(e=>e.willValidate&&!e.validity.valid).map(e=>({id:e.id,message:e.validationMessage})),status:document.querySelector('#reports-status')?.textContent}:null})()`)},null,2)+'\n');} catch(error) {writeFileSync(join(out,'native-input.json'),JSON.stringify({nativeInput,diagnosticError:String(error)},null,2)+'\n');}
 }
 writeFileSync(join(out,'chrome-stderr.txt'),stderr);
 for(const p of pending.values()){clearTimeout(p.timer);p.reject(Error('browser closing'));}pending.clear();socket?.close();chrome.kill();
 await Promise.race([new Promise(resolve=>chrome.once('exit',resolve)),pause(2000)]);if(chrome.exitCode===null)chrome.kill('SIGKILL');
 rmSync(profile,{recursive:true,force:true});writeFileSync(join(markers,'done'),passed?'PASS\n':'FAIL\n');
}
