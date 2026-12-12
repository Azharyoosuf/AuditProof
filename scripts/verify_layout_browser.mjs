import {spawn} from 'node:child_process';
import {mkdtempSync,readFileSync,writeFileSync,rmSync,existsSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
const dir=process.argv[2], out=process.argv[3];
const {url}=JSON.parse(readFileSync(join(dir,'ready.json'),'utf8'));
const profile=mkdtempSync(join(tmpdir(),'auditproof-browser-'));
const chrome=spawn(process.env.AUDITPROOF_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',['--headless','--remote-debugging-pipe','--no-first-run','--no-default-browser-check','--disable-background-networking','--disable-component-update','--disable-sync','--disable-breakpad','--metrics-recording-only','--use-mock-keychain',`--user-data-dir=${profile}`],{stdio:['ignore','ignore','pipe','pipe','pipe']});
let buffer='',sequence=0;const pending=new Map(),exceptions=[],responses=[],submitted=[];let stderr='';chrome.stderr.on('data',b=>{stderr+=b.toString()});
chrome.stdio[4].on('data',b=>{buffer+=b.toString();let i;while((i=buffer.indexOf('\0'))>=0){const raw=buffer.slice(0,i);buffer=buffer.slice(i+1);if(!raw)continue;const m=JSON.parse(raw);if(m.id){const p=pending.get(m.id);if(p){pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(new Error(JSON.stringify(m.error))):p.resolve(m.result)}}else if(m.method==='Runtime.exceptionThrown')exceptions.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text);else if(m.method==='Network.responseReceived'&&m.params.response.url.includes('/api/'))responses.push({path:new URL(m.params.response.url).pathname,status:m.params.response.status});else if(m.method==='Network.requestWillBeSent'&&m.params.request.method==='POST'&&m.params.request.url.endsWith('/api/events'))submitted.push(m.params.request.postData)}});
function send(method,params={},sessionId){return new Promise((resolve,reject)=>{const id=++sequence;pending.set(id,{resolve,reject,timer:setTimeout(()=>{pending.delete(id);reject(new Error('CDP timeout '+method))},45000)});chrome.stdio[3].write(JSON.stringify({id,method,params,...(sessionId?{sessionId}:{})})+'\0')})}
let passed=false;
try{
 const version=await send('Browser.getVersion');const target=await send('Target.createTarget',{url:'about:blank'});const attach=await send('Target.attachToTarget',{targetId:target.targetId,flatten:true});const session=attach.sessionId;
 await send('Page.enable',{},session);await send('Runtime.enable',{},session);await send('Network.enable',{},session);await send('Emulation.setDeviceMetricsOverride',{width:1440,height:1000,deviceScaleFactor:1,mobile:false},session);await send('Page.navigate',{url},session);
 const evaluate=async expression=>{const value=await send('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true},session);if(value.exceptionDetails)throw new Error(JSON.stringify(value.exceptionDetails));return value.result.value;};
 const result=[];
 for(const width of [390,768,1440]){
  await send('Emulation.setDeviceMetricsOverride',{width,height:844,deviceScaleFactor:1,mobile:true},session);
  await send('Page.navigate',{url:url+'/?width='+width+'#security'},session);
  await evaluate(`(async()=>{for(let i=0;i<200;i++){const e=document.querySelector('#view-security');if(document.readyState==='complete'&&e&&!e.hidden&&getComputedStyle(document.querySelector('.shell')).display==='grid')return;await new Promise(r=>setTimeout(r,25))}throw new Error('real visible assets not ready')})()`);
  for(const view of ['security','events','overview','verify']){
   await evaluate(`(()=>{for(const x of document.querySelectorAll('.view'))x.hidden=true;document.querySelector('#view-'+${JSON.stringify(view)}).hidden=false;document.querySelector('#connection').hidden=true;document.querySelector('#tenant-label').textContent='tenant-'+('a'.repeat(100))+' / reviewer'})()`);
   await evaluate(`new Promise(r=>setTimeout(r,100))`);
   const measure=await evaluate(`(()=>{const t=document.querySelector('.table-scroll');let accessible=true;if(${JSON.stringify(view)}==='events'&&(!(t.clientWidth>0)||t.scrollWidth<720||(${width}<820&&t.scrollWidth<=t.clientWidth)))throw new Error('Expected visible scrollable event table');if(${JSON.stringify(view)}==='events'&&t.scrollWidth>t.clientWidth){t.scrollLeft=120;accessible=t.scrollLeft>0;t.scrollLeft=0}return{width:innerWidth,scroll:document.documentElement.scrollWidth,screen:screen.width,tableAccessible:accessible,tableClient:t.clientWidth,tableScroll:t.scrollWidth}})()`);
   result.push({requested:width,view,...measure});
   if(width===390){const shot=await send('Page.captureScreenshot',{format:'png'},session);writeFileSync(join(out,'layout-390-'+view+'.png'),Buffer.from(shot.data,'base64'))}
  }
 }
 writeFileSync(join(out,'layout-measurements.json'),JSON.stringify(result,null,2)+'\n');
 if(result.some(r=>r.width!==r.requested||r.scroll>r.requested||!r.tableAccessible))throw new Error('Viewport/table accessibility failure: '+JSON.stringify(result));
 const screenshot=await send('Page.captureScreenshot',{format:'png'},session);writeFileSync(join(out,'layout-desktop.png'),Buffer.from(screenshot.data,'base64'));
 if(exceptions.length)throw new Error('runtime exceptions: '+exceptions.join(';'));
 writeFileSync(join(out,'layout-browser.json'),JSON.stringify({browser:version.product,measurements:result,consoleRuntimeExceptions:exceptions,passed:true},null,2)+'\n');passed=true;console.log('Actual Chrome layout viewport checks passed');
}finally{
 writeFileSync(join(out,'layout-browser-stderr.txt'),stderr);for(const p of pending.values()){clearTimeout(p.timer);p.reject(new Error('browser closing'))}pending.clear();chrome.kill();await new Promise(resolve=>{chrome.once('exit',resolve);setTimeout(resolve,2000)});rmSync(profile,{recursive:true,force:true});writeFileSync(join(dir,'done'),passed?'PASS\n':'FAIL\n');
}
