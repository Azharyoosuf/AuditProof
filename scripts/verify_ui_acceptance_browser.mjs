import {spawn} from 'node:child_process';
import {mkdtempSync, readFileSync, writeFileSync, rmSync, existsSync} from 'node:fs';
import {join} from 'node:path';
import assert from 'node:assert/strict';

const [markers, out] = process.argv.slice(2);
const fixture = JSON.parse(readFileSync(join(markers, 'ready.json'), 'utf8'));
const {url}=fixture;
const profile = mkdtempSync(join(markers, 'chrome-profile-'));
const chrome = spawn(process.env.AUDITPROOF_CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', [
  '--headless', '--remote-debugging-address=127.0.0.1', '--remote-debugging-port=0',
  '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
  '--disable-component-update', '--disable-sync', '--disable-breakpad',
  '--metrics-recording-only', '--use-mock-keychain', `--user-data-dir=${profile}`,
], {stdio: ['ignore', 'ignore', 'pipe']});
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
const pending = new Map(), exceptions = [], inputs = [], checks = [], network = [], focus = [], keyEvents = [];
let stderr = '', sequence = 0, socket, passed = false, session;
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
  const point = await evaluate(`(() => {const e=document.querySelector(${JSON.stringify(selector)});if(!e||e.disabled||e.hidden)throw Error('Unavailable control '+${JSON.stringify(selector)});e.scrollIntoView({block:'center'});const r=e.getBoundingClientRect();if(!r.width||!r.height)throw Error('Invisible control');return {x:r.x+r.width/2,y:r.y+r.height/2}})()`);
  await send('Input.dispatchMouseEvent', {type: 'mousePressed', button: 'left', clickCount: 1, ...point});
  await send('Input.dispatchMouseEvent', {type: 'mouseReleased', button: 'left', clickCount: 1, ...point});
}
async function type(selector, value) {
  await click(selector);
  assert(await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(selector)})`), `typing focus ${selector}`);
  await send('Input.dispatchKeyEvent', {type: 'keyDown', key: 'a', code: 'KeyA', modifiers: 4, commands:['selectAll']});
  await send('Input.dispatchKeyEvent', {type: 'keyUp', key: 'a', code: 'KeyA', modifiers: 4});
  assert(await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});return e.selectionStart===0&&e.selectionEnd===e.value.length})()`), `select all existing text ${selector}`);
  await send('Input.insertText', {text: value});
  const actual=await evaluate(`document.querySelector(${JSON.stringify(selector)}).value`);
  if(selector!=='#token')inputs.push({selector,expected:value,actual});
  assert.equal(actual,value,`typed input value ${selector}`);
}
const downloads=[], failures=[], samples=[];
const check=(value,message)=>{checks.push({message,passed:!!value});if(!value)failures.push(message);};
async function key(key,code,keyCode,modifiers=0){
 const native={Tab:48,Enter:36,Space:49,Escape:53,Home:115,ArrowDown:125,ArrowUp:126,ArrowLeft:123,ArrowRight:124}[code];
 const text=key==='Enter'?'\r':key===' '?' ':undefined;
 keyEvents.push({key,code,modifiers});
 await send('Input.dispatchKeyEvent',{type:'keyDown',key,code,windowsVirtualKeyCode:keyCode,...(native===undefined?{}:{nativeVirtualKeyCode:native}),modifiers,...(text?{text,unmodifiedText:text}:{})});
 await send('Input.dispatchKeyEvent',{type:'keyUp',key,code,windowsVirtualKeyCode:keyCode,...(native===undefined?{}:{nativeVirtualKeyCode:native}),modifiers});
}
async function recordFocus(label){focus.push({label,...await evaluate(`(()=>{const e=document.activeElement;return{tag:e?.tagName,id:e?.id,type:e?.type,loginSubmit:e===document.querySelector('#login-form button[type=submit]')}})()`)});}
async function targetState(selector){return evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)}),a=document.activeElement,r=e?.getBoundingClientRect(),s=e?getComputedStyle(e):null;return{route:location.hash,active:{tag:a?.tagName,id:a?.id,type:a?.type},target:e?{tag:e.tagName,id:e.id,disabled:!!e.disabled,tabIndex:e.tabIndex,visible:!!(r.width&&r.height&&s.visibility==='visible'&&s.display!=='none'&&!e.closest('[hidden],dialog:not([open])')),width:r.width,height:r.height}:null}})()`);}
async function inspectKeyboardFocus(selector){
 const state=await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)}),s=getComputedStyle(e),r=e.getBoundingClientRect();return{selector:${JSON.stringify(selector)},active:document.activeElement===e,focus:e.matches(':focus'),focusVisible:e.matches(':focus-visible'),documentHasFocus:document.hasFocus(),outlineStyle:s.outlineStyle,outlineWidth:s.outlineWidth,outlineColor:s.outlineColor,enabled:!e.disabled,rect:{x:r.x,y:r.y,width:r.width,height:r.height}}})()`);
 samples.push({keyboardFocus:state});
 const passed=state.outlineStyle!=='none'&&parseFloat(state.outlineWidth)>=2;
 check(passed,'visible keyboard focus '+selector);
 if(!passed){const shot=await send('Page.captureScreenshot',{format:'png'});writeFileSync(join(out,`acceptance-focus-failure-${samples.length}.png`),Buffer.from(shot.data,'base64'));}
}
async function tabTo(selector,reverse=false){
 const trace=[];let steps=0;
 try{
  await until(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});if(!e)return false;const r=e.getBoundingClientRect(),s=getComputedStyle(e);return !e.disabled&&r.width>0&&r.height>0&&s.visibility==='visible'&&s.display!=='none'&&!e.closest('[hidden],dialog:not([open])')})()`,'visible enabled keyboard target '+selector);
  for(let n=0;n<160;n++){
   steps=n;trace.push({step:n,...await targetState(selector)});
   if(await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(selector)})`)){
    if(n>0)await inspectKeyboardFocus(selector);
    return;
   }
   await key('Tab','Tab',9,reverse?8:0);
  }
  throw Error('Native focus traversal could not reach visible enabled '+selector);
 }finally{
  const final=await targetState(selector).catch(()=>null);
  focus.push({label:'native traversal',selector,reverse,steps,first:trace.slice(0,32),last:trace.length>32?trace.slice(-32):[],final});
 }
}
async function activate(selector,space=false){
 await tabTo(selector);
 const view=await evaluate(`document.querySelector(${JSON.stringify(selector)})?.dataset.view||null`);
 await key(space?' ':'Enter',space?'Space':'Enter',space?32:13);
 if(view){
  try{await until(`(()=>{const e=document.querySelector('#view-'+${JSON.stringify(view)}),a=document.querySelector('[data-view="'+${JSON.stringify(view)}+'"]');return e&&!e.hidden&&a?.getAttribute('aria-current')==='page'})()`,'native navigation destination '+view);}
  finally{focus.push({label:'native navigation',destination:view,...await targetState(selector)});}
 }
}
async function nativeSelect(selector,value){
 await tabTo(selector);
 const option=await evaluate(`Array.from(document.querySelector(${JSON.stringify(selector)}).options).find(o=>o.value===${JSON.stringify(value)})?.textContent.trim()`);
 assert(option,'native select target option exists');
 const char=option[0].toLowerCase(),code=/[0-9]/.test(char)?'Digit'+char:'Key'+char.toUpperCase();
 const native={3:20,w:13,c:8,j:38}[char];
 assert(native!==undefined,'known installed macOS native keycode for option typeahead');
 // One native typeahead strategy only; never mutate value or dispatch DOM change.
 await send('Input.dispatchKeyEvent',{type:'keyDown',key:char,code,windowsVirtualKeyCode:char.toUpperCase().charCodeAt(0),nativeVirtualKeyCode:native,text:char,unmodifiedText:char});
 await send('Input.dispatchKeyEvent',{type:'keyUp',key:char,code,windowsVirtualKeyCode:char.toUpperCase().charCodeAt(0),nativeVirtualKeyCode:native});
 await key('Tab','Tab',9);
 const actual=await evaluate(`document.querySelector(${JSON.stringify(selector)}).value`);
 samples.push({nativeSelect:{selector,expected:value,actual,strategy:'native printable typeahead then Tab'}});
 check(actual===value,'native select '+selector+' chooses '+value);
 return actual===value;
}
async function login(actor){
 await until(`!document.querySelector('#connection').hidden`,'signed out');await tabTo('#token');
 await send('Input.insertText',{text:'fin45-'+actor});
 assert(await evaluate(`document.querySelector('#token').value===${JSON.stringify('fin45-'+actor)}`),'native input inserted exact credential (value withheld)');
 await key('Tab','Tab',9);await recordFocus('login after Tab');
 await tabTo('#login-form button[type=submit]');await recordFocus('login submit before Enter');
 assert(await evaluate(`document.activeElement===document.querySelector('#login-form button[type=submit]')`),'native login submit focus');
 await key('Enter','Enter',13);await until(`!document.querySelector('#logout').hidden`,'signed in');
}
async function audit(label){
 const settlement=await evaluate(`(async()=>{const visible=()=>Array.from(document.querySelectorAll('.view')).filter(e=>!e.hidden&&e.getBoundingClientRect().width).map(e=>({id:e.id,opacity:getComputedStyle(e).opacity}));const animations=document.getAnimations().filter(a=>a.playState!=='finished'&&Number.isFinite(a.effect?.getComputedTiming().endTime));const before=visible();let timedOut=false,timer;await Promise.race([Promise.all(animations.map(a=>a.finished.catch(()=>{}))),new Promise(resolve=>{timer=setTimeout(()=>{timedOut=true;resolve()},2000)})]);clearTimeout(timer);return{finiteAnimationsBefore:animations.length,visibleViewsBefore:before,visibleViewsAfter:visible(),timedOut}})()`);
 await until(`Array.from(document.querySelectorAll('.view')).filter(e=>!e.hidden&&e.getBoundingClientRect().width).every(e=>Number(getComputedStyle(e).opacity)===1)`,'settled visible view opacity before '+label+' contrast');
 samples.push({label,animationSettlement:settlement});
 const tree=await send('Accessibility.getFullAXTree');
 const bad=tree.nodes.filter(n=>!n.ignored&&!n.properties?.some(p=>p.name==='disabled'&&p.value?.value===true)&&['button','link','textbox','combobox','checkbox','spinbutton','Date'].includes(n.role?.value)&&!(n.name?.value||'').trim());
 check(bad.length===0,label+' AX interactive names');
 const result=await evaluate(`(()=>{const blend=(a,b)=>[0,1,2].map(i=>a[i]*a[3]+b[i]*(1-a[3]));const color=s=>{const x=s.match(/[\\d.]+/g)?.map(Number);return x?[x[0],x[1],x[2],x[3]??1]:[0,0,0,0]};const lum=c=>c.map(v=>{v/=255;return v<=.04045?v/12.92:((v+.055)/1.055)**2.4}).reduce((s,v,i)=>s+v*[.2126,.7152,.0722][i],0);const fails=[],excluded=[];let tested=0;for(const e of document.querySelectorAll('body *')){const style=getComputedStyle(e),r=e.getBoundingClientRect();if(!r.width||!r.height||style.visibility!=='visible'||e.closest('[hidden],dialog:not([open])')||e.matches(':disabled')||e.closest('[aria-hidden=true]')||!(Array.from(e.childNodes).some(n=>n.nodeType===3&&n.textContent.trim())||e.matches('input:not([type=checkbox]):not([type=file]),textarea,select')))continue;let p=e,chain=[],complex=false;while(p){const s=getComputedStyle(p);if(s.backgroundImage!=='none'||Number(s.opacity)!==1||s.mixBlendMode!=='normal')complex=true;chain.push(color(s.backgroundColor));p=p.parentElement;}if(complex){excluded.push(e.id||e.tagName);continue;}let bg=[255,255,255];for(const c of chain.reverse())bg=blend(c,bg);const fg=blend(color(style.color),bg),a=lum(fg),b=lum(bg),ratio=(Math.max(a,b)+.05)/(Math.min(a,b)+.05);const large=parseFloat(style.fontSize)>=24||(parseFloat(style.fontSize)>=18.666&&parseInt(style.fontWeight)>=700);tested++;if(ratio+.01<(large?3:4.5))fails.push({tag:e.tagName,id:e.id,text:e.textContent.trim().slice(0,70),ratio,required:large?3:4.5});}return{tested,excluded,fails}})()`);
 samples.push({label,unnamedAX:bad.map(n=>({role:n.role?.value,node:n.backendDOMNodeId})),contrast:result});check(result.fails.length===0,label+' rendered text contrast');
}
function waitForChromeExit(timeout){
 if(chrome.exitCode!==null||chrome.signalCode!==null)return Promise.resolve(true);
 return new Promise(resolve=>{
  const exited=()=>{clearTimeout(timer);resolve(true);};
  const timer=setTimeout(()=>{chrome.off('exit',exited);resolve(false);},timeout);
  chrome.once('exit',exited);
 });
}
async function cleanupChrome(){
 const cleanup={termSent:false,killSent:false,exited:false,profileRemoved:false,profileRemovalMaxRetries:10};
 try{
  socket?.close();
  if(chrome.exitCode===null&&chrome.signalCode===null){cleanup.termSent=chrome.kill('SIGTERM');}
  cleanup.exited=await waitForChromeExit(8000);
  if(!cleanup.exited){cleanup.killSent=chrome.kill('SIGKILL');cleanup.exited=await waitForChromeExit(8000);}
  if(!cleanup.exited)throw Error('Owned Chrome child did not exit after bounded TERM/KILL waits');
  // Chrome helpers may release profile entries just after the browser exits.
  // Node retries only this mkdtemp-owned profile for transient filesystem errors.
  rmSync(profile,{recursive:true,force:true,maxRetries:10,retryDelay:100});
  cleanup.profileRemoved=!existsSync(profile);
  if(!cleanup.profileRemoved)throw Error('Owned Chrome profile remains after cleanup');
 }catch(error){cleanup.error=error.message;throw error;}
 finally{writeFileSync(join(out,'acceptance-cleanup.json'),JSON.stringify(cleanup,null,2)+'\n');}
}
try {
 for(let n=0;!existsSync(join(profile,'DevToolsActivePort'));n++){if(n>200||chrome.exitCode!==null)throw Error('Installed Chrome startup failed');await pause(25);}
 const [port,path]=readFileSync(join(profile,'DevToolsActivePort'),'utf8').trim().split('\n');socket=new WebSocket(`ws://127.0.0.1:${port}${path}`);
 await new Promise((resolve,reject)=>{socket.addEventListener('open',resolve,{once:true});socket.addEventListener('error',reject,{once:true});});
 socket.addEventListener('message',event=>{const m=JSON.parse(event.data);if(m.id){const p=pending.get(m.id);if(p){pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(Error(JSON.stringify(m.error))):p.resolve(m.result);}return;}if(m.method==='Network.requestWillBeSent'&&m.params.request.url.startsWith(url+'/api/'))network.push({event:'request',path:new URL(m.params.request.url).pathname,method:m.params.request.method});if(m.method==='Network.responseReceived'&&m.params.response.url.startsWith(url+'/api/'))network.push({event:'response',path:new URL(m.params.response.url).pathname,status:m.params.response.status});if(m.method==='Runtime.exceptionThrown')exceptions.push(m.params.exceptionDetails.text);if(m.method==='Browser.downloadWillBegin')downloads.push({...m.params,state:'started'});if(m.method==='Browser.downloadProgress'){const d=downloads.find(d=>d.guid===m.params.guid);if(d)Object.assign(d,m.params);}});
 const version=await send('Browser.getVersion',{},null);
 await send('Browser.setDownloadBehavior',{behavior:'allowAndName',downloadPath:join(markers,'downloads'),eventsEnabled:true},null);
 const target=await send('Target.createTarget',{url:'about:blank'},null);session=(await send('Target.attachToTarget',{targetId:target.targetId,flatten:true},null)).sessionId;
 for(const domain of ['Page','Runtime','Network','DOM','Accessibility'])await send(`${domain}.enable`);
 await send('Emulation.setDeviceMetricsOverride',{width:1440,height:1000,deviceScaleFactor:1,mobile:false});
 await send('Page.navigate',{url});await until(`document.readyState==='complete'&&!!document.querySelector('#schedule-form')`,'real assets');await audit('signed out');
 await login('checker');await activate('[data-view="reports"]');await until(`!document.querySelector('#view-reports').hidden`,'Reports');
 // A reload restores the route and resets sequential focus to the document.
 await send('Page.reload');await pause(150);await until(`!document.querySelector('#view-reports').hidden&&document.querySelector('#connection').hidden`,'reports reload');
 await recordFocus('after actual Reports reload');samples.push({beforeSkip:await evaluate(`({hasFocus:document.hasFocus(),activeTag:document.activeElement.tagName,activeId:document.activeElement.id})`)});await key('Tab','Tab',9);check(await evaluate(`document.activeElement.matches('.skip-link')`),'first Tab reaches skip link');
 check(await evaluate(`getComputedStyle(document.activeElement).outlineStyle!=='none'||document.activeElement.getBoundingClientRect().top>=0`),'skip link visible on focus');
 await key('Enter','Enter',13);await pause(100);check(await evaluate(`!document.querySelector('#view-reports').hidden&&document.activeElement.id==='main'`),'skip link keeps Reports and focuses main');
 // Continue remaining probes even when the targeted skip regression fails.
 await activate('[data-view="reports"]');await nativeSelect('#schedule-kind','30_day');await nativeSelect('#schedule-kind','year');await nativeSelect('#schedule-kind','week');
 await tabTo('#schedule-first-from');const dateBefore=await evaluate(`document.querySelector('#schedule-first-from').value`);await key('ArrowUp','ArrowUp',38);await key('ArrowRight','ArrowRight',39);await key('ArrowUp','ArrowUp',38);await key('ArrowRight','ArrowRight',39);await key('ArrowUp','ArrowUp',38);await key('Tab','Tab',9);const date=await evaluate(`({type:document.querySelector('#schedule-first-from').type,value:document.querySelector('#schedule-first-from').value})`);check(date.type==='date'&&date.value!==dateBefore,'native date ArrowUp changes date without type/value mutation');samples.push({nativeDate:date});
 await key('Tab','Tab',9,8);check(await evaluate(`document.activeElement.id==='schedule-first-from'`),'Shift Tab returns to date');
 await activate('[data-view="events"]');await until(`!!document.querySelector('#events-body button')`,'real event details');
 await activate('#events-body button',true);await until(`document.querySelector('#event-dialog').open`,'Space opens event dialog');check(await evaluate(`document.activeElement.closest('#event-dialog')!==null`),'dialog initial focus');await key('Escape','Escape',27);check(await evaluate(`!document.querySelector('#event-dialog').open&&document.activeElement.matches('#events-body button')`),'Escape returns dialog focus');
 await activate('[data-view="reconciliation"]');await type('#run-id',fixture.run);await activate('#run-load');await until(`!document.querySelector('#run-panel').hidden`,'populated nonempty run');await activate('[data-view="reports"]');await type('#capture-id',fixture.capture);await activate('#reports-load');await until(`document.querySelector('#reports-history').textContent.includes(${JSON.stringify(fixture.report)})`,'populated report history');
 await type('#report-id',fixture.report);await activate('#report-load');await until(`document.querySelector('#report-result').textContent.includes(${JSON.stringify(fixture.report)})`,'nonempty report detail');
 const originalTenant=await evaluate(`document.querySelector('#tenant-label').textContent`);await evaluate(`document.querySelector('#tenant-label').textContent='synthetic-layout-tenant-'+('a'.repeat(128))+' / reviewer'`);
 for(const width of [320,390,768,1440]){
  await send('Emulation.setDeviceMetricsOverride',{width,height:1000,deviceScaleFactor:1,mobile:width<820});
  for(const view of ['overview','events','imports','reconciliation','reports','verify','security']){
   await activate(`[data-view="${view}"]`);await until(`!document.querySelector('#view-${view}').hidden`,'route '+view);await pause(40);
   const measurement=await evaluate(`(()=>{const tables=Array.from(document.querySelectorAll('#view-${view} .table-scroll')).filter(e=>e.getBoundingClientRect().width).map(e=>{e.scrollLeft=100;const x={client:e.clientWidth,scroll:e.scrollWidth,moved:e.scrollLeft};e.scrollLeft=0;return x});return{width:innerWidth,scroll:document.documentElement.scrollWidth,tables}})()`);
   if(measurement.scroll>width){const overflow=await evaluate(`Array.from(document.querySelectorAll('body *')).flatMap(e=>{const r=e.getBoundingClientRect(),s=getComputedStyle(e);if(!r.width||!r.height||s.visibility!=='visible'||e.closest('[hidden],dialog:not([open]),nav,.table-scroll'))return[];if(r.right<=innerWidth+.5&&r.left>=-.5&&e.scrollWidth<=e.clientWidth+1)return[];return[{tag:e.tagName,id:e.id,className:e.className,rect:{x:r.x,y:r.y,width:r.width,right:r.right},clientWidth:e.clientWidth,scrollWidth:e.scrollWidth,display:s.display,gridTemplateColumns:s.gridTemplateColumns,whiteSpace:s.whiteSpace,overflowX:s.overflowX,overflowWrap:s.overflowWrap,minWidth:s.minWidth,text:e.textContent.trim().slice(0,96)}]})`);samples.push({overflowDiagnostics:{width,view,documentScroll:measurement.scroll,elements:overflow}});}
   check(measurement.width===width&&measurement.scroll<=width,`${width} ${view} page reflow`);check(measurement.tables.every(t=>t.scroll<=t.client||t.moved>0),`${width} ${view} local table scrolling`);samples.push({width,view,...measurement});await audit(`${width} ${view}`);
   if(width===320||width===1440){const shot=await send('Page.captureScreenshot',{format:'png'});writeFileSync(join(out,`acceptance-${width}-${view}.png`),Buffer.from(shot.data,'base64'));}
  }
  check(await evaluate(`(()=>{const e=document.querySelector('#logout'),r=e.getBoundingClientRect();return !e.hidden&&r.width>0&&r.height>0&&getComputedStyle(e).visibility==='visible'})()`),`${width} mobile/desktop sign out visible`);
 }
 await evaluate(`document.querySelector('#tenant-label').textContent=${JSON.stringify(originalTenant)}`);
 await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'reduce'}]});
 check(await evaluate(`matchMedia('(prefers-reduced-motion: reduce)').matches&&Array.from(document.querySelectorAll('.button,nav a')).every(e=>getComputedStyle(e).transitionDuration.split(',').every(t=>parseFloat(t)===0))`),'reduced motion suppresses transitions');
 await activate('[data-view="reports"]');
 await until(`!document.querySelector('#view-reports').hidden&&document.querySelector('[data-view=reports]').getAttribute('aria-current')==='page'`,'Reports active after layout');
 await until(`(()=>{const e=document.querySelector('#report-status-refresh'),r=e.getBoundingClientRect();return !e.disabled&&r.width>0&&r.height>0})()`,'visible enabled publication status control');
 await recordFocus('Reports active before publication probe');
 await activate('#report-status-refresh');await until(`!document.querySelector('#report-status-refresh').disabled&&document.querySelector('#reports-ledger-status').textContent.includes('Checked at')`,'real publication status');
 await send('Network.setBlockedURLs',{urls:['*/api/status']});await activate('#report-status-refresh');await until(`document.querySelector('#reports-ledger-status').textContent.includes('Publication status unavailable.')`,'actual status network failure');check(await evaluate(`document.querySelector('#reports-ledger-status').dataset.tone==='danger'`),'network failure clears prior publication success');await send('Network.setBlockedURLs',{urls:[]});
 for(const kind of ['report','run'])for(const format of ['json','csv']){
  await type(kind==='report'?'#report-export-id':'#report-run-id',fixture[kind]);const selected=await nativeSelect(kind==='report'?'#report-export-format':'#run-export-format',format);
  if(!selected)continue;
  const n=downloads.length;await activate(kind==='report'?'#report-export':'#run-export');
  for(let i=0;i<400&&!(downloads.length>n&&downloads[n].state==='completed');i++)await pause(25);
  assert.equal(downloads[n]?.state,'completed','actual Chrome download completed');Object.assign(downloads[n],{kind,format});assert(existsSync(join(markers,'downloads',downloads[n].guid)),'download manager saved file');
 }
 writeFileSync(join(markers,'downloads.json'),JSON.stringify(downloads,null,2)+'\n');for(const d of downloads)writeFileSync(join(out,`${d.kind}.${d.format}`),readFileSync(join(markers,'downloads',d.guid)));
 for(const actor of ['preparer','auditor']){await activate('#logout');await login(actor);await audit('named '+actor);}
 await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
 // Assert mobile signout is genuinely keyboard reachable as well as displayed.
 if(await evaluate(`document.querySelector('#logout').getBoundingClientRect().width>0`)){await activate('#logout');await until(`!document.querySelector('#connection').hidden`,'mobile keyboard sign out');}
 check(await evaluate(`localStorage.length===0&&sessionStorage.length===0&&!location.href.includes('fin45-')`),'credentials absent from browser storage and URL');check(exceptions.length===0,'no runtime exceptions');
 writeFileSync(join(out,'acceptance-browser.json'),JSON.stringify({browser:version.product,checks,samples,downloads,failures,exceptions,limitations:['Computed contrast excludes background images, opacity, blend modes, disabled and decorative nodes.','Screenshots require human inspection; no screen reader or native OS Save dialog claim.','Schedule kind/date keyboard interaction does not by itself assert creation or issue-due.']},null,2)+'\n');
 assert.equal(failures.length,0,failures.join('\n'));passed=true;console.log('Actual Chrome UI acceptance passed');
} catch(error) {
 let state={};try{await recordFocus('failure');state=await evaluate(`({loginError:document.querySelector('#login-error')?.textContent,tokenLength:document.querySelector('#token')?.value.length,connectionHidden:document.querySelector('#connection')?.hidden,route:location.hash})`);const shot=await send('Page.captureScreenshot',{format:'png'});writeFileSync(join(out,'acceptance-failure.png'),Buffer.from(shot.data,'base64'));}catch(diagnosticError){state.diagnosticError=diagnosticError.message;}
 writeFileSync(join(out,'acceptance-error.json'),JSON.stringify({error:error.message,focus,network,keyEvents,state},null,2)+'\n');throw error;
} finally {
 writeFileSync(join(out,'acceptance-probes.json'),JSON.stringify({checks,samples,downloads,failures,exceptions,focus,network,keyEvents},null,2)+'\n');writeFileSync(join(out,'acceptance-browser-stderr.txt'),stderr);
 for(const p of pending.values())clearTimeout(p.timer);pending.clear();
 try{await cleanupChrome();}catch(error){passed=false;throw error;}finally{writeFileSync(join(markers,'done'),passed?'PASS\n':'FAIL\n');}
}
