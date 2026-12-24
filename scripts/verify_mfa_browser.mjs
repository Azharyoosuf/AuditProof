// Attach to an owner-started, isolated Chrome. Never start services or browsers.
import { readFileSync, writeFileSync, mkdirSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import assert from 'node:assert/strict';

const configPath = process.argv[2];
assert(configPath, 'Usage: node scripts/verify_mfa_browser.mjs /private/path/input.json');
assert.equal(statSync(configPath).mode & 0o077, 0, 'Input must have private permissions');
const { baseURL, token, ticket, outputDir, cdpURL } = JSON.parse(readFileSync(configPath, 'utf8'));
const origin = new URL(baseURL);
assert(['localhost', '127.0.0.1', '[::1]'].includes(origin.hostname), 'Local fixture required');
assert(token && ticket && outputDir && cdpURL, 'Missing fixture input');
const endpoint = new URL(cdpURL);
assert(['localhost', '127.0.0.1', '[::1]'].includes(endpoint.hostname), 'Local CDP required');
mkdirSync(outputDir, { recursive: true, mode: 0o700 });
const pending = new Map(), checks = [], responses = [], failures = [], exceptions = [], diagnostics = [];
let socket, session, contextId, targetId, sequence = 0, passed = false, browser, intentionalCancellation = false;
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
function send(method, params = {}, sessionId = session) {
  return new Promise((resolve, reject) => {
    const id = ++sequence;
    const timer = setTimeout(() => { pending.delete(id); reject(new Error(`CDP timeout: ${method}`)); }, 20000);
    pending.set(id, { resolve, reject, timer });
    socket.send(JSON.stringify({ id, method, params, ...(sessionId ? { sessionId } : {}) }));
  });
}
async function evaluate(expression) {
  const result = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
  // Do not persist exception values: evaluated expressions can contain secrets.
  if (result.exceptionDetails) throw new Error('Browser evaluation failed');
  return result.result.value;
}
async function until(expression, label) {
  for (let i = 0; i < 400; i++) { if (await evaluate(expression)) return; await pause(25); }
  try {
    const diagnostic = await evaluate(`({readyState:document.readyState,loginError:document.querySelector('#login-error')?.textContent||'',loginDisabled:document.querySelector('#login-submit')?.disabled,logoutHidden:document.querySelector('#logout')?.hidden,activeElement:document.activeElement?.id,tokenEmpty:!document.querySelector('#token')?.value,ticketEmpty:!document.querySelector('#enrollment-ticket')?.value})`);
    diagnostic.loginError = diagnostic.loginError.split(token).join('[redacted]').split(ticket).join('[redacted]').slice(0, 500);
    diagnostics.push({ stage: label, ...diagnostic });
  } catch { diagnostics.push({ stage: label, unavailable: true }); }
  throw new Error(`Timed out: ${label}`);
}
function check(label, value) { assert(value, label); checks.push({ label, passed: true }); }
async function click(selector) {
  await evaluate(`document.querySelector(${JSON.stringify(selector)}).scrollIntoView({block:'center'})`);
  const point = await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)}),r=e.getBoundingClientRect();if(e.disabled||!r.width||!r.height)throw Error();return {x:r.x+r.width/2,y:r.y+r.height/2}})()`);
  await send('Input.dispatchMouseEvent', { type: 'mousePressed', button: 'left', clickCount: 1, ...point });
  await send('Input.dispatchMouseEvent', { type: 'mouseReleased', button: 'left', clickCount: 1, ...point });
}
async function type(selector, value) {
  await click(selector);
  check(`typing focus ${selector}`, await evaluate(`document.activeElement===document.querySelector(${JSON.stringify(selector)})`));
  await send('Input.insertText', { text: value });
  check(`typed value matches ${selector}`, await evaluate(`document.querySelector(${JSON.stringify(selector)}).value===${JSON.stringify(value)}`));
}
const sessionStatus = `fetch('/api/session',{cache:'no-store'}).then(async r=>({status:r.status,body:r.ok?await r.json():null}))`;
async function loggedOut() {
  check('unauthenticated session denied', (await evaluate(sessionStatus)).status === 401);
  check('secret inputs cleared', await evaluate(`!document.querySelector('#token').value&&!document.querySelector('#enrollment-ticket').value`));
}
async function beginLogin() { await type('#token', token); await click('#login-submit'); }
try {
  socket = new WebSocket(cdpURL);
  await new Promise((resolve, reject) => { socket.addEventListener('open', resolve, { once: true }); socket.addEventListener('error', () => reject(new Error('CDP connection failed')), { once: true }); });
  socket.addEventListener('message', event => {
    const message = JSON.parse(event.data);
    if (message.id) { const p = pending.get(message.id); if (p) { pending.delete(message.id); clearTimeout(p.timer); message.error ? p.reject(new Error('CDP command failed')) : p.resolve(message.result); } return; }
    if (message.sessionId !== session) return;
    if (message.method === 'Runtime.exceptionThrown') exceptions.push({ kind: 'uncaught runtime exception' });
    if (message.method === 'Runtime.consoleAPICalled' && ['error', 'warning'].includes(message.params.type)) exceptions.push({ kind: `console ${message.params.type}` });
    if (message.method === 'Network.responseReceived') { const r = message.params.response, u = new URL(r.url); if (u.origin === origin.origin) responses.push({ path: u.pathname, status: r.status }); }
    if (message.method === 'Network.loadingFailed') failures.push({ error: message.params.errorText, canceled: message.params.canceled === true, expected: intentionalCancellation && message.params.canceled === true && message.params.errorText === 'net::ERR_ABORTED' });
  });
  browser = (await send('Browser.getVersion')).product;
  contextId = (await send('Target.createBrowserContext')).browserContextId;
  targetId = (await send('Target.createTarget', { url: 'about:blank', browserContextId: contextId })).targetId;
  session = (await send('Target.attachToTarget', { targetId, flatten: true })).sessionId;
  for (const domain of ['Page', 'Runtime', 'Network']) await send(`${domain}.enable`);
  await send('WebAuthn.enable', { enableUI: false });
  const { authenticatorId } = await send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'usb', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 1000, deviceScaleFactor: 1, mobile: false });
  await send('Page.navigate', { url: origin.href });
  await until(`document.readyState==='complete'&&!!document.querySelector('#enrollment-ticket')`, 'MFA console');
  await loggedOut();
  const bearer = await evaluate(`(async()=>{const paths=['/api/session','/api/status','/api/events?limit=1','/api/verify','/api/export'];return Promise.all(paths.map(async path=>({path,status:(await fetch(path,{headers:{Authorization:${JSON.stringify('Bearer ' + token)}}})).status})))})()`);
  check('named human bearer denied on protected ledger routes', bearer.every(result => result.status === 401 || result.status === 403));
  checks.push({ label: 'bearer route statuses', results: bearer });
  await click('.enrollment-options summary');
  await type('#token', token); await type('#enrollment-ticket', ticket); await click('#login-submit');
  await until(`!document.querySelector('#logout').hidden&&!document.querySelector('#login-submit').disabled`, 'enrollment and separate login');
  const identity = await evaluate(sessionStatus);
  check('actual UI enrollment and login yield MFA verified session', identity.status === 200 && identity.body.mfa_verified === true);
  check('separate enrollment finish and login finish observed', responses.some(r => r.path === '/api/session/mfa/enroll/finish' && r.status === 201) && responses.some(r => r.path === '/api/session/mfa/finish' && r.status === 200));
  check('secret inputs empty after success', await evaluate(`!document.querySelector('#token').value&&!document.querySelector('#enrollment-ticket').value`));
  const cookies = (await send('Network.getCookies', { urls: [origin.href] })).cookies;
  check('session cookie is HttpOnly', cookies.some(cookie => ['auditproof_session', '__Host-auditproof_session'].includes(cookie.name) && cookie.httpOnly && cookie.sameSite === 'Strict'));
  const missingCSRF = await evaluate(`fetch('/api/session',{method:'DELETE'}).then(r=>r.status)`);
  check('cookie mutation without CSRF denied', missingCSRF === 403);
  const originDenied = await fetch(new URL('/api/session', origin), { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: 'http://invalid.example' }, body: JSON.stringify({ token }) });
  check('wrong origin login denied', originDenied.status === 403);
  writeFileSync(join(outputDir, 'mfa-authenticated.png'), Buffer.from((await send('Page.captureScreenshot', { format: 'png' })).data, 'base64'), { mode: 0o600 });
  await click('#logout');
  await until(`document.querySelector('#logout').hidden&&!document.querySelector('#login-submit').disabled`, 'logout'); await loggedOut();
  // Native browser assertion with preferred UV deliberately probes server-required UV.
  // No authenticator bytes or signatures are constructed or modified here.
  const syntheticCredentials = (await send('WebAuthn.getCredentials', { authenticatorId })).credentials;
  check('synthetic credential available for presence-only device probe', syntheticCredentials.length > 0);
  await send('WebAuthn.setAutomaticPresenceSimulation', { authenticatorId, enabled: false });
  const presenceOnlyId = (await send('WebAuthn.addVirtualAuthenticator', { options: {
    protocol: 'ctap2', transport: 'usb', hasResidentKey: true,
    hasUserVerification: false, automaticPresenceSimulation: true,
  } })).authenticatorId;
  // CDP transfers the synthetic fixture credential; never persist or log its key.
  for (const credential of syntheticCredentials) {
    await send('WebAuthn.addCredential', { authenticatorId: presenceOnlyId, credential });
  }
  const negative = await evaluate(`(async()=>{
    const {publicKeyOptions,credentialJSON}=await import('/mfa.mjs');
    const begin=await fetch('/api/session',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({token:${JSON.stringify(token)}})});
    const start=await begin.json();if(begin.status!==202)return {begin:begin.status};
    const options=publicKeyOptions(start.options);options.userVerification='preferred';options.timeout=3000;
    try{const credential=await navigator.credentials.get({publicKey:options});
      const finish=await fetch('/api/session/mfa/finish',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF-Token':start.csrf_token},body:JSON.stringify({ceremony_id:start.ceremony_id,csrf_token:start.csrf_token,credential:credentialJSON(credential)})});return {begin:begin.status,finish:finish.status};
    }catch{return {begin:begin.status,browserRejected:true};}
  })()`);
  checks.push({ label: 'presence-only native assertion outcome', result: {
    begin: negative.begin ?? null, finish: negative.finish ?? null,
    browserRejected: negative.browserRejected === true,
    serverUVCheckObserved: negative.finish !== undefined,
  } });
  await send('WebAuthn.removeVirtualAuthenticator', { authenticatorId: presenceOnlyId });
  check('presence-only assertion reaches server and is rejected', negative.begin === 202 && [401,403].includes(negative.finish));
  await loggedOut();
  await send('WebAuthn.setUserVerified', { authenticatorId, isUserVerified: true });
  await send('WebAuthn.setAutomaticPresenceSimulation', { authenticatorId, enabled: false });
  // Inject only an AbortSignal to reproduce cancellation of the actual UI's native request.
  await evaluate(`(()=>{const original=navigator.credentials.get.bind(navigator.credentials);navigator.credentials.get=options=>{navigator.credentials.get=original;const controller=new AbortController();setTimeout(()=>controller.abort(),0);return original({...options,signal:controller.signal})};})()`);
  intentionalCancellation = true;
  await beginLogin();
  await until(`!document.querySelector('#login-submit').disabled&&!!document.querySelector('#login-error').textContent`, 'canceled UI login');
  intentionalCancellation = false;
  check('cancellation error and keyboard focus restored', await evaluate(`/canceled|expired/i.test(document.querySelector('#login-error').textContent)&&document.activeElement.id==='token'`));
  await loggedOut();
  check('browser storage empty and URL has no secrets', await evaluate(`localStorage.length===0&&sessionStorage.length===0&&!location.search`));
  await send('WebAuthn.setAutomaticPresenceSimulation', { authenticatorId, enabled: true });
  await send('WebAuthn.setUserVerified', { authenticatorId, isUserVerified: true });
  await beginLogin();
  await until(`!document.querySelector('#logout').hidden&&!document.querySelector('#login-submit').disabled`, 'final recovery session login');
  const finalIdentity = await evaluate(sessionStatus);
  check('fresh session for independent recovery check is MFA verified', finalIdentity.status === 200 && finalIdentity.body.mfa_verified === true && !!finalIdentity.body.csrf_token);
  const finalCookies = (await send('Network.getCookies', { urls: [origin.href] })).cookies;
  const recoveryCookie = finalCookies.find(cookie => ['auditproof_session', '__Host-auditproof_session'].includes(cookie.name) && cookie.httpOnly);
  check('fresh recovery session cookie exists', !!recoveryCookie);
  // Remains server-valid after context disposal; root verifies before/after CLI recovery.
  writeFileSync(join(dirname(configPath), 'recovery-session.json'), JSON.stringify({ cookie: recoveryCookie.name + '=' + recoveryCookie.value, csrf: finalIdentity.body.csrf_token }) + '\n', { mode: 0o600, flag: 'wx' });
  check('no unexpected network failures', failures.every(failure => failure.expected));
  check('no uncaught runtime or console errors', exceptions.length === 0);
  passed = true;
} catch (error) {
  // Error messages are driver labels only; never include evaluated values or config.
  checks.push({ label: error.message, passed: false });
  process.exitCode = 1;
} finally {
  if (contextId) {
    try { await send('Target.disposeBrowserContext', { browserContextId: contextId }, null); }
    catch { checks.push({ label: 'browser context cleanup failed', passed: false }); passed = false; process.exitCode = 1; }
  }
  if (failures.some(failure => !failure.expected)) { passed = false; process.exitCode = 1; }
  writeFileSync(join(outputDir, 'mfa-browser.json'), JSON.stringify({ passed, browser, checks, responses, failures, exceptions, diagnostics, limits: ['Virtual CTAP2 only; native devices and Safari unverified', 'Cancellation uses an injected AbortSignal', 'Database effects require independent fixture SQL evidence'] }, null, 2) + '\n', { mode: 0o600 });
  for (const p of pending.values()) { clearTimeout(p.timer); p.reject(new Error('CDP closing')); }
  socket?.close();
  console.log(passed ? 'MFA browser checks passed' : 'MFA browser checks failed; see private evidence');
}
