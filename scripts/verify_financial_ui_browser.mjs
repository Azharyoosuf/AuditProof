import {spawn} from 'node:child_process';
import {mkdtempSync, readFileSync, writeFileSync, rmSync, existsSync} from 'node:fs';
import {join} from 'node:path';
import assert from 'node:assert/strict';

const [markers, out] = process.argv.slice(2);
const {url} = JSON.parse(readFileSync(join(markers, 'ready.json'), 'utf8'));
const profile = mkdtempSync(join(markers, 'chrome-profile-'));
const chrome = spawn(process.env.AUDITPROOF_CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', [
  '--headless', '--remote-debugging-address=127.0.0.1', '--remote-debugging-port=0',
  '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
  '--disable-component-update', '--disable-sync', '--disable-breakpad',
  '--metrics-recording-only', '--use-mock-keychain', `--user-data-dir=${profile}`,
], {stdio: ['ignore', 'ignore', 'pipe']});
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
const pending = new Map(), exceptions = [], responses = [], checks = [], finalizePayloads = [];
let stderr = '', sequence = 0, socket, passed = false, session, dropFinalize = false, intercepted = false;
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
  await until(`(()=>{const e=document.querySelector(${JSON.stringify(selector)}),r=e.getBoundingClientRect(),x=r.x+r.width/2,y=r.y+r.height/2,h=document.elementFromPoint(x,y);return x>=0&&y>=0&&x<innerWidth&&y<innerHeight&&(h===e||e.contains(h))})()`, `unobstructed control ${selector}`);
  const point = await evaluate(`(() => {const r=document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2}})()`);
  await send('Input.dispatchMouseEvent', {type: 'mousePressed', button: 'left', clickCount: 1, ...point});
  await send('Input.dispatchMouseEvent', {type: 'mouseReleased', button: 'left', clickCount: 1, ...point});
}
async function type(selector, value) {
  await click(selector);
  assert(await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(selector)})`),`typing focus ${selector}`);
  if (selector === '#review-reason') checks.push({probe:'review typing focus',focused:await evaluate(`document.activeElement===document.querySelector('#review-reason')`)});
  await send('Input.dispatchKeyEvent', {type: 'keyDown', key: 'a', code: 'KeyA', modifiers: 4, commands:['selectAll']});
  await send('Input.dispatchKeyEvent', {type: 'keyUp', key: 'a', code: 'KeyA', modifiers: 4});
  assert(await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});return e.selectionStart===0&&e.selectionEnd===e.value.length})()`),`select all ${selector}`);
  await send('Input.insertText', {text: value});
  assert(await evaluate(`document.querySelector(${JSON.stringify(selector)}).value===${JSON.stringify(value)}`),`typed value ${selector}`);
  if (selector === '#review-reason') checks.push({probe:'review typing result',matches:await evaluate(`document.querySelector('#review-reason').value===${JSON.stringify(value)}`)});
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

async function upload(path, kind) {
  await select('#import-kind',kind);
  const {root}=await send('DOM.getDocument');
  const {nodeId}=await send('DOM.querySelector',{nodeId:root.nodeId,selector:'#import-file'});
  await send('DOM.setFileInputFiles',{nodeId,files:[path]});
  await click('#stage-submit');
  await until(`document.querySelector('#import-preview').textContent.includes(${JSON.stringify(path.split('/').pop())})`, 'stage preview filename');
}
async function login(role) {
  await until(`!document.querySelector('#connection').hidden`, 'login visible');
  await type('#token',`synthetic-financial-ui-${role}`);
  await click('#login-form button[type=submit]');
  await until(`!document.querySelector('#logout').hidden`, 'authenticated session');
}
async function logout() {
  await click('#logout');
  await until(`!document.querySelector('#connection').hidden`, 'logout');
  assert(await evaluate(`!document.querySelector('#import-preview').textContent.trim()&&!document.querySelector('#run-result').textContent.trim()&&!document.querySelector('#accepted-sources').textContent.trim()&&!document.querySelector('#run-id').value&&!document.querySelector('#review-reason').value&&!document.querySelector('#import-file').value`), 'sensitive finance state cleared');
}
try {
  for(let n=0;!existsSync(join(profile,'DevToolsActivePort'));n++) {
    if(n>200||chrome.exitCode!==null)throw new Error('Installed Chrome startup failed');
    await pause(25);
  }
  const [port,path]=readFileSync(join(profile,'DevToolsActivePort'),'utf8').trim().split('\n');
  socket=new WebSocket(`ws://127.0.0.1:${port}${path}`);
  await new Promise((resolve,reject)=>{socket.addEventListener('open',resolve,{once:true});socket.addEventListener('error',reject,{once:true});});
  socket.addEventListener('message',event=>{
    const message=JSON.parse(event.data);
    if(message.id){const p=pending.get(message.id);if(p){pending.delete(message.id);clearTimeout(p.timer);message.error?p.reject(new Error(JSON.stringify(message.error))):p.resolve(message.result);}return;}
    if(message.method==='Runtime.exceptionThrown')exceptions.push(message.params.exceptionDetails.text);
    if(message.method==='Network.responseReceived'&&message.params.response.url.includes('/api/'))responses.push({path:new URL(message.params.response.url).pathname,status:message.params.response.status});
    if(message.method==='Network.requestWillBeSent'&&message.params.request.url.endsWith('/finalize'))finalizePayloads.push(message.params.request.postData);
    if(message.method==='Fetch.requestPaused') {
      const p=message.params;
      if(dropFinalize&&p.request.url.endsWith('/finalize')&&p.responseStatusCode===201){dropFinalize=false;intercepted=true;send('Fetch.failRequest',{requestId:p.requestId,errorReason:'Failed'}).catch(()=>{});}
      else send('Fetch.continueRequest',{requestId:p.requestId}).catch(()=>{});
    }
  });
  const version=await send('Browser.getVersion');
  const target=await send('Target.createTarget',{url:'about:blank'});
  session=(await send('Target.attachToTarget',{targetId:target.targetId,flatten:true})).sessionId;
  for(const domain of ['Page','Runtime','Network','DOM'])await send(`${domain}.enable`);
  await send('Emulation.setDeviceMetricsOverride',{width:1440,height:1000,deviceScaleFactor:1,mobile:false});
  await send('Page.navigate',{url});
  await until(`document.readyState==='complete'&&!!document.querySelector('#import-form')`,'real finance assets');
  await login('preparer');await click('[data-view="imports"]');
  const invalid=join(profile,'invalid.csv');writeFileSync(invalid,'invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,1e3,INR\n');
  await upload(invalid,'invoice');
  assert(await evaluate(`document.querySelector('#finalize-submit').disabled`),'invalid CSV cannot finalize');
  checks.push('invalid CSV preview disables finalization');
  const hostile='<img src=x onerror=window.__financeInjected=1>.csv';
  const invoice=join(profile,hostile), payment=join(profile,'payments.csv');
  writeFileSync(invoice,'invoice_id,party_id,invoice_date,amount,currency\n'+Array.from({length:91},(_,i)=>`I${i+1},P,2026-01-01,999999999999.99,INR`).join('\n')+'\n');
  writeFileSync(payment,'payment_id,invoice_id,party_id,payment_date,amount,currency\n'+Array.from({length:91},(_,i)=>`P${i+1},I${i+1},P,2026-01-02,999999999999.${i===90?'98':'99'},INR`).join('\n')+'\n');
  await upload(invoice,'invoice');
  assert(await evaluate(`!window.__financeInjected&&!document.querySelector('#import-preview img')`),'filename rendered safely');
  assert(await evaluate(`document.querySelector('#import-preview').textContent.includes('90999999999999.09 INR')`),'exact preview paise above 2^53');
  assert(await evaluate(`document.querySelector('#finalize-submit').disabled`),'digest confirmation required');
  await click('#digest-confirm');
  await send('Fetch.enable',{patterns:[{urlPattern:'*/finalize',requestStage:'Response'}]});dropFinalize=true;
  await click('#finalize-submit');
  await until(`!document.querySelector('#finalize-submit').disabled`, 'ambiguous finalize retry available');
  assert(intercepted,'committed finalize response was interrupted');
  await click('#finalize-submit');
  await until(`document.querySelector('#accepted-sources').textContent.match(/[0-9a-f]{8}-[0-9a-f-]{27,}/)`,'accepted replay source');
  await send('Fetch.disable');
  assert(finalizePayloads.length>=2&&finalizePayloads[0]===finalizePayloads[1],'ambiguous retry preserves exact finalize payload');
  const invoiceID=await evaluate(`document.querySelector('#invoice-source-id').value`);
  assert.match(invoiceID,/^[0-9a-f-]{36}$/);
  await upload(payment,'payment');await click('#digest-confirm');await click('#finalize-submit');
  await until(`!!document.querySelector('#payment-source-id').value`,'payment source handoff');
  checks.push('native file upload, hostile filename, exact paise, explicit digest, ambiguous retry, source ID handoff');
  await click('[data-view="reconciliation"]');
  for(const [selector,value]of [['#invoice-from','2026-01-01'],['#invoice-to','2026-02-01'],['#payments-before','2026-02-01']]) {
    // Date controls expose typed ISO dates via the browser's native segmented input.
    await evaluate(`document.querySelector(${JSON.stringify(selector)}).type='text'`);
    await type(selector,value);
  }
  await click('#run-create');
  await until(`document.querySelector('#run-result').textContent.includes('90999999999999.09 INR')`,'immutable run loaded');
  await evaluate(`(()=>{const f=document.querySelector('#review-form');window.__financialReviewProbe={submit:0,invalid:[]};f.addEventListener('submit',()=>window.__financialReviewProbe.submit++,true);f.addEventListener('invalid',e=>window.__financialReviewProbe.invalid.push(e.target.id),true);})()`);
  const runID=await evaluate(`document.querySelector('#run-id').value`);assert.match(runID,/^[0-9a-f-]{36}$/);
  assert(await evaluate(`document.querySelector('#run-result').textContent.includes('100 shown / 182 total · truncated')`),'bounded results explicitly disclose truncation');
  await select('#review-kind','proposal');await select('#review-target','invoice:91');
  await type('#review-reason','Investigate the one paise balance');await click('#review-submit');
  await until(`window.__financialReviewProbe.submit>0`,'native review submission');
  await until(`document.querySelector('#run-result').textContent.includes('Investigate the one paise balance')`,'proposal persisted and read');
  checks.push('run creation, exact summary, exception proposal');
  const measurements=[];
  for(const width of [390,768,1440]) {
    await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:width<800});
    for(const view of ['imports','reconciliation']) {
      await click(`[data-view="${view}"]`);await pause(50);
      const measure=await evaluate(`({width:innerWidth,scroll:document.documentElement.scrollWidth,tables:[...document.querySelectorAll('#view-${view} .table-scroll')].filter(e=>e.getBoundingClientRect().width).map(e=>{e.scrollLeft=120;const accessible=e.scrollWidth<=e.clientWidth||e.scrollLeft>0;e.scrollLeft=0;return {client:e.clientWidth,scroll:e.scrollWidth,accessible}})})`);
      measure.overflow = await evaluate(`Array.from(document.querySelectorAll('body *')).filter(e=>{const r=e.getBoundingClientRect();return r.width&&r.right>innerWidth+1&&!e.closest('.table-scroll')}).slice(0,25).map(e=>({tag:e.tagName,id:e.id,class:e.className,right:e.getBoundingClientRect().right,width:e.getBoundingClientRect().width}))`);
      writeFileSync(join(out,'layout-progress.json'),JSON.stringify([...measurements,{view,...measure}],null,2)+'\n');
      writeFileSync(join(out,`${view}-${width}.png`),Buffer.from((await send('Page.captureScreenshot',{format:'png'})).data,'base64'));
      if(measure.width!==width||measure.scroll>width) {
        const diagnosis=await evaluate(`(()=>({viewport:{inner:innerWidth,client:document.documentElement.clientWidth,visual:visualViewport.width},overflow:Array.from(document.querySelectorAll('body *')).filter(e=>{const r=e.getBoundingClientRect();return r.width&&r.right>${width}+1&&!e.closest('.table-scroll')&&!e.closest('.sidebar nav')}).map(e=>({tag:e.tagName,id:e.id,class:e.className,right:e.getBoundingClientRect().right,width:e.getBoundingClientRect().width,text:e.textContent.slice(0,100)}))}))()`);
        writeFileSync(join(out,'layout-diagnosis.json'),JSON.stringify(diagnosis,null,2)+'\n');
      }
      assert(measure.width===width&&measure.scroll<=width,`${view} viewport overflow at ${width}`);
      assert(measure.tables.every(t=>t.accessible),`${view} table overflow remains scrollable at ${width}`);
      measurements.push({view,...measure});
      writeFileSync(join(out,`${view}-${width}.png`),Buffer.from((await send('Page.captureScreenshot',{format:'png'})).data,'base64'));
    }
  }
  await logout();await login('reviewer');await click('[data-view="reconciliation"]');
  await type('#run-id',runID);await click('#run-load');
  await until(`document.querySelector('#run-result').textContent.includes('Investigate the one paise balance')`,'reviewer reads maker proposal');
  await select('#review-kind','disposition');
  const proposal=await evaluate(`Array.from(document.querySelector('#proposal-id').options).map(o=>o.value).find(v=>v)`);assert(proposal);
  await select('#proposal-id',proposal);await select('#review-decision','needs_information');
  await type('#review-reason','Remaining one paise needs information');await click('#review-submit');
  await until(`document.querySelector('#run-result').textContent.includes('Remaining one paise needs information')`,'independent disposition');
  await type('#approval-reason','Reviewed exact scope; unresolved one paise remains');await click('#approval-confirm');await click('#approval-submit');
  await until(`document.querySelector('#run-result').textContent.includes('Reviewed exact scope; unresolved one paise remains')`,'approval persisted and read');
  checks.push('distinct reviewer disposition and explicit approval retain unresolved variance');
  await logout();await login('auditor');await click('[data-view="reconciliation"]');await type('#run-id',runID);await click('#run-load');
  await until(`document.querySelector('#run-result').textContent.includes('Reviewed exact scope; unresolved one paise remains')`,'auditor reads approved run');
  assert(await evaluate(`['#stage-submit','#finalize-submit','#run-create','#review-submit','#approval-submit'].every(s=>{const e=document.querySelector(s);return e.disabled||e.hidden||!e.getBoundingClientRect().width})`),'auditor has no enabled mutation controls');
  assert(await evaluate(`localStorage.length===0&&sessionStorage.length===0&&!location.href.includes('synthetic-')`),'credentials/data absent from browser storage/URL');
  await logout();checks.push('read-only auditor, session clearing, empty browser storage');
  assert.equal(exceptions.length,0,'no uncaught browser exceptions');
  writeFileSync(join(out,'financial-browser.json'),JSON.stringify({browser:version.product,checks,measurements,responses,consoleRuntimeExceptions:exceptions,passed:true},null,2)+'\n');
  passed=true;console.log('Actual Chrome financial UI journeys passed');
} finally {
  let diagnosticState=null,diagnosticError=null;
  try {
    diagnosticState=await evaluate(`({active:document.activeElement?.id,reasonLength:document.querySelector('#review-reason')?.value.length,probe:window.__financialReviewProbe||null})`);
    if(!passed)writeFileSync(join(out,'financial-failure.png'),Buffer.from((await send('Page.captureScreenshot',{format:'png'})).data,'base64'));
  } catch(error) { diagnosticError=String(error); }
  writeFileSync(join(out,'financial-probes.json'),JSON.stringify({checks,responses,consoleRuntimeExceptions:exceptions,state:diagnosticState,diagnosticError},null,2)+'\n');
  writeFileSync(join(out,'chrome-stderr.txt'),stderr);
  for(const p of pending.values()){clearTimeout(p.timer);p.reject(new Error('browser closing'));}pending.clear();
  socket?.close();chrome.kill();
  await Promise.race([new Promise(resolve=>chrome.once('exit',resolve)),pause(2000)]);
  if(chrome.exitCode===null)chrome.kill('SIGKILL');
  rmSync(profile,{recursive:true,force:true});writeFileSync(join(markers,'done'),passed?'PASS\n':'FAIL\n');
}
