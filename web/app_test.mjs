import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import * as helpers from './public/helpers.mjs';

const source = await readFile(new URL('./public/app.js', import.meta.url), 'utf8');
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
}

async function harness() {
  const elements = new Map();
  const get = id => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const requests = [];
  const app = { count: 205, failRecent: false, failStatus: false, pendingRecent: null, pendingStatus: null, verifyResponse: response({ title: 'verification unavailable' }, 503) };
  const context = vm.createContext({
    helpers, Headers, Date, URL, console,
    setTimeout: () => 0, clearTimeout() {},
    location: { hash: '' }, window: { addEventListener() {} },
    document: { getElementById: get, querySelectorAll: () => [], createElement: () => new Element() },
    FormData: class { constructor(form) { this.fields = form.fields; } get(name) { return this.fields[name] ?? ''; } },
    fetch: async (path, options) => {
      requests.push({ path, options });
      if (path === '/api/session') return options.method === 'DELETE' ? response(null, 204) : response({ title: 'unauthorized' }, 401);
      if (path === '/api/status') return app.pendingStatus || (app.failStatus ? response({ title: 'database unavailable' }, 503) : response({ record_count: app.count }));
      if (path === '/api/verify') return app.verifyResponse;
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
  const script = source.replace(/^import .*;\n/, 'const { eventMatches, integrityState, parseEventData, readableError, shortHash } = helpers;\n');
  await vm.runInContext(`(async () => { ${script}\n globalThis.appState = state; })()`, context);
  return { app, get, requests, state: context.appState, click: id => get(id).listeners.get('click')({ currentTarget: get(id) }) };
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
