import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import * as helpers from './public/helpers.mjs';
import { connectWithMFA, mfaError } from './public/mfa.mjs';

const source = await readFile(process.env.AUDITPROOF_APP_TEST_SOURCE || new URL('./public/app.js', import.meta.url), 'utf8');
const event = sequence => ({ sequence, id: `event-${sequence}`, actor: 'actor', action: `action-${sequence}`, resource: 'resource', data: {}, occurred_at: '2026-12-04T00:00:00Z', hash_chain: 'hash' });
const response = (body, status = 200) => ({ ok: status >= 200 && status < 300, status, json: async () => body });

class Element {
  children = [];
  listeners = new Map();
  dataset = {};
  value = '';
  textContent = '';
  append(...children) { this.children.push(...children); }
  replaceChildren(...children) { this.children = children; }
  setAttribute() {}
  removeAttribute() {}
  addEventListener(name, handler) { this.listeners.set(name, handler); }
  close() { this.open = false; }
  reset() {}
  focus() { this.focused = true; }
  click() { this.clicked = true; }
  remove() { this.removed = true; }
}

async function harness() {
  const elements = new Map();
  const get = id => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const requests = [];
  const financeSuspensions = [];
  const reportLifecycle = { sessions: [], suspensions: [] };
  const created = [], revokedURLs = [];
  class BrowserURL extends URL {
    static createObjectURL() { return 'blob:synthetic-export'; }
    static revokeObjectURL(value) { revokedURLs.push(value); }
  }
  const app = { count: 205, failRecent: false, failStatus: false, pendingRecent: null, pendingStatus: null, verifyResponse: response({ title: 'verification unavailable' }, 503), session: null };
  const context = vm.createContext({
    helpers, connectWithMFA, mfaError, Headers, Date, URL: BrowserURL, console,
    createFinanceConsole: config => {
      app.financeConfig = config;
      return { sessionChanged() {}, clear() {}, suspend(message) { financeSuspensions.push(message); } };
    },
    createReportsConsole: config => {
      app.reportConfig = config;
      return { sessionChanged(session) { reportLifecycle.sessions.push(session); }, clear() {}, suspend(message) { reportLifecycle.suspensions.push(message); } };
    },
    setTimeout: () => 0, clearTimeout() {},
    location: { hash: '' }, window: { addEventListener() {} },
    document: { getElementById: get, querySelectorAll: () => [], body: new Element(), createElement: tag => { const el = new Element(); el.tagName = tag; created.push(el); return el; } },
    FormData: class { constructor(form) { this.fields = form.fields; } get(name) { return this.fields[name] ?? ''; } },
    fetch: async (path, options) => {
      requests.push({ path, options });
      if (path === '/api/session') {
        if (options.method === 'POST' && app.mfaStart) return response(app.mfaStart, 202);
        if (options.method === 'DELETE' && app.pendingDelete) return app.pendingDelete;
        if (app.sessionFailure && !options.method) return response({ title: 'session service unavailable' }, 503);
        return options.method === 'DELETE' ? response(null, 204) : app.session ? response(app.session) : response({ title: 'unauthorized' }, 401);
      }
      if (path === '/api/status') return app.pendingStatus || (app.failStatus ? response({ title: 'database unavailable' }, 503) : response({ record_count: app.count }));
      if (path === '/api/verify') return app.verifyResponse;
      if (path === '/api/export') return app.exportResponse || response({});
      if (path === '/api/events' && options.method === 'POST' && app.pendingAppend) return app.pendingAppend;
      if (options.method === 'POST') return response({ sequence: ++app.count }, 201);
      const query = new URL(path, 'http://localhost').searchParams;
      const after = Number(query.get('after'));
      const limit = Number(query.get('limit'));
      if (limit === 5 && app.pendingRecent) return app.pendingRecent;
      if (limit === 5 && app.failRecent) return response({ title: 'recent unavailable' }, 503);
      const events = Array.from({ length: Math.min(limit, Math.max(0, app.count - after)) }, (_, i) => event(after + i + 1));
      return response({ events, next_after: events.at(-1)?.sequence ?? after });
    },
  });
  const script = 'const { eventMatches, integrityState, parseEventData, readableError, shortHash } = helpers;\n' + source.replace(/^import .*;\n/gm, '');
  await vm.runInContext(`(async () => { ${script}\n globalThis.appState = state; globalThis.appApi = api; })()`, context);
  return { app, get, requests, financeSuspensions, reportLifecycle, state: context.appState, location: context.location, api: context.appApi, FormData: context.FormData, downloads: () => created.filter(el => el.tagName === 'a' && el.clicked), revokedURLs, click: id => get(id).listeners.get('click')({ currentTarget: get(id), preventDefault() {} }) };
}

test('actual append handler preserves raw JSON data and safely encodes metadata', async () => {
  const h = await harness();
  const form = h.get('append-form');
  for (const data of ['{"n":9007199254740993}', '{"n":1.0}', '{"n":1,"n":2}']) {
    form.fields = { actor: 'actor"\\line', action: 'action', resource: 'resource', data };
    await form.listeners.get('submit')({ preventDefault() {}, currentTarget: form, submitter: new Element() });
    const body = h.requests.filter(request => request.path === '/api/events').at(-1).options.body;
    assert.ok(body.includes(`"data":${data}`), body);
    assert.equal(JSON.parse(body).actor, form.fields.actor);
  }
  const before = h.requests.filter(request => request.path === '/api/events').length;
  form.fields.data = '[]';
  await form.listeners.get('submit')({ preventDefault() {}, currentTarget: form, submitter: new Element() });
  assert.equal(h.requests.filter(request => request.path === '/api/events').length, before);
});

test('actual refresh loads newest five independently of ledger pagination and after append', async () => {
  const h = await harness();
  await h.click('refresh');
  const recent = () => h.get('recent-events').children.map(row => row.children[1].children[0].textContent);
  assert.deepEqual(recent(), ['action-205', 'action-204', 'action-203', 'action-202', 'action-201']);
  assert.equal(h.state.events[0].sequence, 1);
  await h.click('load-more');
  assert.equal(h.state.events.length, 200);
  assert.equal(recent()[0], 'action-205');
  const form = h.get('append-form');
  form.fields = { actor: 'actor', action: 'action', resource: 'resource', data: '{}' };
  await form.listeners.get('submit')({ preventDefault() {}, currentTarget: form, submitter: new Element() });
  assert.equal(recent()[0], 'action-206');
  assert.equal(h.requests.filter(request => request.path.includes('limit=5')).length, 2);
});

test('recent fetch failure and status failure clear old recent data', async () => {
  const h = await harness();
  await h.click('refresh');
  h.app.failRecent = true;
  await h.click('refresh');
  assert.equal(h.get('recent-events').children[0].children[0].textContent, 'Recent events unavailable');
  h.app.failRecent = false;
  await h.click('refresh');
  h.app.failStatus = true;
  await h.click('refresh');
  assert.equal(h.get('recent-events').children[0].children[0].textContent, 'Recent events unavailable');
});

test('logout prevents an in-flight recent response from restoring tenant data', async () => {
  const h = await harness();
  let release;
  h.app.pendingRecent = new Promise(resolve => { release = resolve; });
  const refresh = h.click('refresh');
  for (let i = 0; i < 20 && !h.requests.some(request => request.path.includes('limit=5')); i++) await new Promise(resolve => setImmediate(resolve));
  assert.ok(h.requests.some(request => request.path.includes('limit=5')), 'refresh must fetch a bounded recent page');
  await h.click('logout');
  release(response({ events: [event(205)], next_after: 205 }));
  await refresh;
  assert.equal(h.state.recentEvents.length, 0);
  assert.equal(h.state.session, null);
});

test('an older refresh cannot replace a newer recent page', async () => {
  const h = await harness();
  let release;
  h.app.pendingRecent = new Promise(resolve => { release = resolve; });
  const older = h.click('refresh');
  for (let i = 0; i < 20 && !h.requests.some(request => request.path.includes('limit=5')); i++) await new Promise(resolve => setImmediate(resolve));
  assert.ok(h.requests.some(request => request.path.includes('limit=5')));
  h.app.pendingRecent = null;
  h.app.count = 206;
  await h.click('refresh');
  release(response({ events: [event(205)], next_after: 205 }));
  await older;
  assert.equal(h.get('recent-events').children[0].children[1].children[0].textContent, 'action-206');
});

test('empty and short histories use one bounded recent request', async () => {
  const h = await harness();
  h.app.count = 0;
  await h.click('refresh');
  assert.equal(h.get('recent-events').children[0].children[0].textContent, 'Your audit history starts here');
  h.app.count = 2;
  await h.click('refresh');
  assert.equal(h.get('recent-events').children.length, 2);
  assert.equal(h.get('recent-events').children[0].children[1].children[0].textContent, 'action-2');
  assert.equal(h.requests.filter(request => request.path === '/api/events?after=0&limit=5').length, 2);
});

test('older status success cannot re-green a newer verification failure', async () => {
  const h = await harness();
  let release;
  h.app.pendingStatus = new Promise(resolve => { release = resolve; });
  const refresh = h.click('refresh');
  await h.click('verify-now');
  assert.equal(h.state.status.unavailable, true);
  release(response({ record_count: 205, checkpoint_status: 'verified', verification: { valid: true } }));
  await refresh;
  assert.equal(h.state.status.unavailable, true);
  assert.equal(h.get('integrity-title').textContent, 'Verification unavailable');
});

test('older status error cannot replace a newer verification result', async () => {
  const h = await harness();
  let release;
  h.app.pendingStatus = new Promise(resolve => { release = resolve; });
  h.app.verifyResponse = response({ record_count: 205, checkpoint_status: 'verified', verification: { valid: true } });
  const refresh = h.click('refresh');
  await h.click('verify-now');
  release(response({ title: 'old database failure' }, 503));
  await refresh;
  assert.equal(h.state.status.verification.valid, true);
  assert.equal(h.get('integrity-title').textContent, 'Checkpoint verified');
});

test('named session scopes control actions and refresh updates grants or clears revoked identity', async () => {
  const h = await harness();
  h.app.session = { tenant_id: 'tenant', principal_id: 'alice', kind: 'human', roles: ['preparer'], scopes: ['events:read', 'finance:import'], csrf_token: 'synthetic' };
  h.get('token').value = 'synthetic-login';
  await h.get('login-form').listeners.get('submit')({ preventDefault() {}, submitter: new Element() });
  assert.equal(h.get('tenant-label').textContent, 'tenant / alice / preparer');
  assert.equal(h.get('open-append').hidden, true);
  assert.equal(h.get('export').hidden, true);
  h.app.session = { ...h.app.session, roles: ['auditor'], scopes: ['events:read', 'evidence:export'] };
  await h.click('refresh');
  assert.equal(h.get('tenant-label').textContent, 'tenant / alice / auditor');
  assert.equal(h.get('export').hidden, false);
  assert.equal(h.get('open-append').hidden, true);
  h.app.session = null;
  await h.click('refresh');
  assert.equal(h.state.session, null);
  assert.equal(h.get('tenant-label').textContent, 'Not connected');
  assert.equal(h.get('export').hidden, true);
});

test('an old-session unauthorized response cannot clear a replacement session', async () => {
  const h = await harness();
  const login = async principal => {
    h.app.session = { tenant_id: 'tenant', principal_id: principal, kind: 'human', roles: ['auditor'], scopes: ['events:read'], csrf_token: 'synthetic-' + principal };
    h.get('token').value = 'synthetic-' + principal;
    await h.get('login-form').listeners.get('submit')({ preventDefault() {}, submitter: new Element() });
  };
  await login('alice');
  let release;
  h.app.pendingStatus = new Promise(resolve => { release = resolve; });
  const before = h.requests.filter(request => request.path === '/api/status').length;
  const oldRefresh = h.click('refresh');
  for (let i = 0; i < 30 && h.requests.filter(request => request.path === '/api/status').length === before; i++) await new Promise(resolve => setImmediate(resolve));
  assert.ok(h.requests.filter(request => request.path === '/api/status').length > before);
  await h.click('logout');
  h.app.pendingStatus = null;
  await login('bob');
  release(response({ title: 'expired session' }, 401));
  await oldRefresh;
  assert.equal(h.state.session?.principal_id, 'bob');
  assert.equal(h.get('tenant-label').textContent, 'tenant / bob / auditor');
});

test('shared API preserves native multipart boundaries and sends the session CSRF token', async () => {
  const h = await harness();
  h.state.session = { csrf_token: 'synthetic-csrf' };
  const body = new h.FormData({ fields: {} });
  await h.api('/api/finance/imports', { method: 'POST', body });
  const request = h.requests.at(-1);
  assert.equal(request.options.body, body);
  assert.equal(request.options.headers.has('Content-Type'), false);
  assert.equal(request.options.headers.get('X-CSRF-Token'), 'synthetic-csrf');
  await h.api('/api/finance/runs', { method: 'POST', body: '{}' });
  assert.equal(h.requests.at(-1).options.headers.get('Content-Type'), 'application/json');
});

test('failed financial authorization refresh surfaces its specific error before a command', async () => {
  const h = await harness();
  h.app.sessionFailure = true;
  const before = h.requests.filter(request => request.options.method === 'POST').length;
  await assert.rejects(h.app.financeConfig.refreshSession(), /session service unavailable/);
  assert.equal(h.financeSuspensions.at(-1), 'session service unavailable');
  assert.equal(h.reportLifecycle.suspensions.at(-1), 'session service unavailable');
  assert.equal(h.requests.filter(request => request.options.method === 'POST').length, before);
});

test('report controller receives refreshed scopes and logout clearing through the application lifecycle', async () => {
  const h = await harness();
  h.app.session = { tenant_id: 'tenant', principal_id: 'reviewer', kind: 'human', roles: ['reviewer'], scopes: ['finance:view', 'finance:report', 'finance:export'], csrf_token: 'synthetic-reports' };
  h.get('token').value = 'synthetic-reports';
  await h.get('login-form').listeners.get('submit')({ preventDefault() {}, submitter: new Element() });
  assert.ok(h.reportLifecycle.sessions.at(-1).scopes.includes('finance:report'));
  h.app.session = { ...h.app.session, roles: ['preparer'], scopes: ['finance:view'] };
  await h.click('refresh');
  assert.deepEqual([...h.reportLifecycle.sessions.at(-1).scopes], ['finance:view']);
  await h.click('logout');
  assert.equal(h.reportLifecycle.sessions.at(-1), null);
});

async function exportSession(h) {
  h.app.session = { tenant_id: 'tenant', principal_id: 'auditor', kind: 'human', roles: ['auditor'], scopes: ['events:read', 'evidence:export'], csrf_token: 'synthetic-export' };
  h.get('token').value = 'synthetic-export';
  await h.get('login-form').listeners.get('submit')({ preventDefault() {}, submitter: new Element() });
}

test('ledger export cannot download after logout during fetch or response body', async () => {
  for (const phase of ['fetch', 'body']) {
    const h = await harness(); await exportSession(h);
    let release, started = false;
    const deferred = new Promise(resolve => { release = resolve; });
    const raw = { ok: true, status: 200, blob: async () => { started = true; return phase === 'body' ? deferred : 'old-tenant-bytes'; } };
    h.app.exportResponse = phase === 'fetch' ? deferred : raw;
    const exporting = h.click('export');
    for (let i = 0; i < 30 && (phase === 'body' ? !started : !h.requests.some(r => r.path === '/api/export')); i++) await new Promise(resolve => setImmediate(resolve));
    assert.ok(phase === 'body' ? started : h.requests.some(r => r.path === '/api/export'));
    await h.click('logout');
    release(phase === 'fetch' ? raw : 'old-tenant-bytes');
    await exporting;
    assert.equal(h.downloads().length, 0, phase);
  }
});

test('ledger export rechecks permission after body and preserves ordinary authorized downloads', async () => {
  for (const revoked of [true, false]) {
    const h = await harness(); await exportSession(h);
    h.app.exportResponse = { ok: true, status: 200, blob: async () => { if (revoked) h.app.session = { ...h.app.session, scopes: ['events:read'] }; return 'exact-raw-blob'; } };
    await h.click('export');
    assert.equal(h.downloads().length, revoked ? 0 : 1);
  }
});

test('skip link focuses main without changing the financial route', async () => {
  const h = await harness(); h.location.hash = '#reports';
  await h.click('skip-to-content');
  assert.equal(h.location.hash, '#reports');
  assert.equal(h.get('main').focused, true);
});

test('logout intent clears browser authority and blocks login until server reply settles', async () => {
  const h = await harness(); await exportSession(h);
  let release;
  h.app.pendingDelete = new Promise(resolve => { release = resolve; });
  const signingOut = h.click('logout');
  assert.equal(h.state.session, null);
  const before = h.requests.filter(r => r.path === '/api/session' && r.options.method === 'POST').length;
  h.get('token').value = 'another-token';
  await h.get('login-form').listeners.get('submit')({ preventDefault() {}, submitter: new Element() });
  assert.equal(h.requests.filter(r => r.path === '/api/session' && r.options.method === 'POST').length, before);
  release(response(null, 204)); await signingOut;
  assert.equal(h.get('login-submit').disabled, false);
});

test('old append completion after logout cannot restore dialog feedback or refresh a session', async () => {
  const h = await harness(); await exportSession(h);
  const form = h.get('append-form'); form.fields = { actor: 'old-actor', action: 'old-action', resource: 'old-resource', data: '{}' };
  let release;
  h.app.pendingAppend = new Promise(resolve => { release = resolve; });
  const append = form.listeners.get('submit')({ preventDefault() {}, currentTarget: form, submitter: new Element() });
  await h.click('logout');
  const before = h.requests.length;
  release(response({ sequence: 999 }, 201)); await append;
  assert.equal(h.requests.length, before);
  assert.doesNotMatch(h.get('notification').textContent, /999/);
  assert.equal(h.state.session, null);
});


test('MFA finish preserves ceremony CSRF over an existing local session token', async () => {
  const h = await harness();
  h.state.session = { tenant_id: 'tenant', csrf_token: 'previous-session-csrf' };
  h.app.session = { tenant_id: 'tenant', csrf_token: 'final-session-csrf' };
  h.app.mfaStart = {
    mfa_required: true, ceremony_id: 'ceremony', csrf_token: 'ceremony-csrf',
    options: { publicKey: { challenge: 'AQ', userVerification: 'required' } },
  };
  const session = await connectWithMFA({
    api: h.api, token: 'synthetic-token',
    credentials: { get: async () => ({ toJSON: () => ({ id: 'synthetic-id', type: 'public-key', response: {} }) }) },
  });
  const finish = h.requests.find(request => request.path === '/api/session/mfa/finish');
  assert.ok(finish);
  assert.equal(finish.options.headers.get('X-CSRF-Token'), 'ceremony-csrf');
  assert.equal(JSON.parse(finish.options.body).csrf_token, 'ceremony-csrf');
  assert.equal(session.csrf_token, 'final-session-csrf');
  await h.api('/api/finance/runs', { method: 'POST', body: '{}' });
  assert.equal(h.requests.at(-1).options.headers.get('X-CSRF-Token'), 'previous-session-csrf');
});
