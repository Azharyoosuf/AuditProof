import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFile } from 'node:fs/promises';
import * as helpers from './public/finance-helpers.mjs';
import { integrityState } from './public/helpers.mjs';
const source = (await readFile(new URL('./public/reports.mjs', import.meta.url), 'utf8')).replace(/^import .*;\n/gm, '').replace('export function createReportsConsole', 'function createReportsConsole');
const id = '10000000-0000-0000-0000-000000000001';
const other = '10000000-0000-0000-0000-000000000002';
const deferred = () => { let resolve; const promise = new Promise(r => { resolve = r; }); return { promise, resolve }; };
function harness() {
  const els = new Map(), links = [], created = [], revoked = [], requests = [];
  class Element {
    value = ''; textContent = ''; dataset = {}; children = []; handlers = {}; disabled = false;
    constructor(tag = '') { this.tag = tag; }
    append(...nodes) { this.children.push(...nodes); for (const n of nodes) if (n.id) els.set(n.id, n); }
    replaceChildren(...nodes) { this.children = []; this.append(...nodes); }
    addEventListener(name, callback) { this.handlers[name] = callback; }
    querySelectorAll() { return []; }
    setAttribute() {}
    reset() {}
    remove() {}
    click() { links.push(this); }
  }
  const get = key => { if (!els.has(key)) els.set(key, new Element()); return els.get(key); };
  let session = { tenant_id: 'tenant', principal_id: 'one', kind: 'human', scopes: ['schedule', 'view', 'report', 'export'].map(x => 'finance:' + x) };
  let responder = async () => [], refresh = async () => controller.sessionChanged(session);
  const api = async (path, options = {}) => { requests.push({ path, ...options }); return responder(path, options); };
  const context = vm.createContext({ ...helpers, integrityState, document: { getElementById: get, createElement: tag => new Element(tag), body: new Element() }, URL: { createObjectURL: blob => { created.push(blob); return 'blob:test'; }, revokeObjectURL: url => revoked.push(url) }, crypto: { randomUUID: (() => { let n = 0; return () => 'request-' + ++n; })() } });
  vm.runInContext(source + '\nglobalThis.factory = createReportsConsole;', context);
  const controller = context.factory({ api, getSession: () => session, refreshSession: () => refresh() });
  controller.sessionChanged(session);
  get('report-mode').value = 'initial'; get('report-export-format').value = 'json'; get('run-export-format').value = 'json';
  return { get, controller, requests, links, created, revoked, setResponder: fn => responder = fn, setRefresh: fn => refresh = fn, setSession: value => { session = value; controller.sessionChanged(value); }, session: () => session, event: (key, name = 'submit') => get(key).handlers[name]({ preventDefault() {} }), text: key => { const walk = e => e.textContent + e.children.map(walk).join(' '); return walk(get(key)); } };
}
const reportResult = (summary = null) => ({ report: { id, capture_id: other, version: 1, period: {}, selection: { missing_input: !summary }, status: summary ? 'unapproved' : 'missing_input', review_status: 'not_assessed', summary, run: summary ? { rows: [] } : null, exception_count: summary ? 0 : null }, manifest_sha256: 'a'.repeat(64) });

test('actual controller reads raw arrays, caps history, and distinguishes missing from exact zero totals', async () => {
  const h = harness(); h.setResponder(async () => Array.from({ length: 105 }, (_, i) => ({ id, kind: String(i) })));
  await h.event('schedules-load', 'click'); assert.match(h.text('schedules-result'), /100 shown \/ 105 total.*truncated/);
  h.get('report-id').value = id; h.setResponder(async () => reportResult()); await h.event('report-load-form');
  assert.match(h.text('report-result'), /Totals unavailable/); assert.match(h.text('report-result'), /Unapproved/);
  h.setResponder(async () => reportResult({ due_paise: '0', applied_paise: '9007199254740993' })); await h.event('report-load-form');
  assert.match(h.text('report-result'), /0.00 INR/); assert.match(h.text('report-result'), /90071992547409.93 INR/);
});

test('registration and amendment preserve exact ambiguous request bytes; ticks never promise replay', async () => {
  const h = harness(); h.get('schedule-kind').value = 'week'; h.get('schedule-first-from').value = '2026-12-14';
  h.setResponder(async () => { throw new Error('network'); });
  await h.event('schedule-form'); await h.event('schedule-form');
  assert.equal(h.requests[0].body, h.requests[1].body);
  h.get('capture-id').value = other; h.setResponder(async () => []); await h.event('capture-load-form');
  h.get('report-mode').value = 'amend'; h.get('report-previous-sha256').value = 'b'.repeat(64); h.get('report-reason').value = 'fresh inputs';
  h.setResponder(async () => { throw new Error('lost response'); }); await h.event('report-create-form'); await h.event('report-create-form');
  const commands = h.requests.filter(x => x.path === '/api/finance/reports'); assert.equal(commands[0].body, commands[1].body);
  assert.equal(JSON.parse(commands[0].body).expected_previous_sha256, 'b'.repeat(64));
  h.get('schedule-id').value = id; h.get('capture-limit').value = '1'; await h.event('capture-tick-form');
  assert.match(h.text('reports-status'), /Inspect durable.*not a replayable batch/); assert.doesNotMatch(h.text('reports-status'), /reuse the exact request ID/);
});

test('stale history and failed detail reads cannot restore actionable data', async () => {
  const h = harness(), d = deferred(); h.get('report-id').value = id; h.setResponder(() => d.promise);
  const read = h.event('report-load-form'); await Promise.resolve(); await Promise.resolve();
  h.setSession({ ...h.session(), principal_id: 'two' }); d.resolve(reportResult()); await read;
  assert.equal(h.text('report-result'), ''); assert.equal(h.get('report-create').disabled, true);
  h.setResponder(async () => { throw Object.assign(new Error('conflict'), { status: 409 }); }); await h.event('report-load-form');
  assert.equal(h.get('report-create').disabled, true);
});

test('raw Blob bytes download with deterministic UUID filename and URL cleanup', async () => {
  const h = harness(), blob = new Blob(['{ "raw":9007199254740993 }\n']); h.get('report-export-id').value = id;
  h.setResponder(async () => ({ blob: async () => blob })); await h.event('report-export-form');
  assert.equal(h.created[0], blob); assert.equal(h.links.length, 1); assert.equal(h.links[0].download, `auditproof-report-${id}.json`); assert.deepEqual(h.revoked, ['blob:test']);
});

test('logout, selected-ID changes and grant revocation during awaited download body suppress all files', async () => {
  for (const change of [h => h.setSession(null), h => { h.get('report-export-id').value = other; h.event('report-export-form', 'input'); }, h => h.setSession({ ...h.session(), scopes: ['finance:view'] })]) {
    const h = harness(), d = deferred(), bodyStarted = deferred(); h.get('report-export-id').value = id;
    h.setResponder(async () => ({ blob: () => { bodyStarted.resolve(); return d.promise; } }));
    const download = h.event('report-export-form'); await bodyStarted.promise; change(h); d.resolve(new Blob(['bytes'])); await download;
    assert.equal(h.created.length, 0); assert.equal(h.links.length, 0);
  }
});

test('export rechecks policy after body; pending evidence differs from invalid trust; status failure replaces success', async () => {
  const h = harness(); h.get('report-export-id').value = id;
  let refreshes = 0; h.setRefresh(async () => { if (++refreshes === 2) h.setSession({ ...h.session(), scopes: ['finance:view'] }); });
  h.setResponder(async () => ({ blob: async () => new Blob(['bytes']) })); await h.event('report-export-form'); assert.equal(h.links.length, 0);
  const q = harness(); q.get('report-export-id').value = id;
  q.setResponder(async () => { throw Object.assign(new Error('report_evidence_pending_publication'), { status: 409 }); }); await q.event('report-export-form'); assert.match(q.text('reports-status'), /Evidence pending publication/); assert.equal(q.created.length, 0);
  q.setResponder(async () => { throw Object.assign(new Error('required_trust_invalid'), { status: 409 }); }); await q.event('report-export-form'); assert.match(q.text('reports-status'), /trust or evidence validation failed/);
  q.setResponder(async () => ({ checkpoint_status: 'retained', verification: { valid: true } })); await q.event('report-status-refresh', 'click'); assert.match(q.text('reports-ledger-status'), /Retention verified/);
  q.setResponder(async () => { throw new Error('offline'); }); await q.event('report-status-refresh', 'click'); assert.match(q.text('reports-ledger-status'), /unavailable/); assert.doesNotMatch(q.text('reports-ledger-status'), /Retention verified/);
});

test('same-identity permission outage retains frozen command while old responses cannot erase replacement retry', async () => {
  const h = harness(); h.get('schedule-kind').value = 'week'; h.get('schedule-first-from').value = '2026-12-14';
  const old = deferred(), started = deferred();
  h.setResponder(() => { started.resolve(); return old.promise; });
  const first = h.event('schedule-form'); await started.promise;
  h.controller.suspend('policy offline');
  h.setSession(h.session());
  h.setResponder(async () => { throw new Error('ambiguous replacement'); });
  await h.event('schedule-form');
  old.resolve({ schedule: { id } }); await first;
  await h.event('schedule-form');
  assert.equal(h.requests.length, 3);
  assert.equal(h.requests[0].body, h.requests[1].body);
  assert.equal(h.requests[1].body, h.requests[2].body);
});

test('stale fetch response and changed inputs suppress download before consuming the body', async () => {
  const h = harness(), response = deferred(), started = deferred(); let bodyCalls = 0;
  h.get('report-run-id').value = id; h.get('run-export-format').value = 'csv';
  h.setResponder(() => { started.resolve(); return response.promise; });
  const download = h.event('run-export-form'); await started.promise;
  h.get('report-run-id').value = other; h.event('run-export-form', 'input');
  response.resolve({ blob: async () => { bodyCalls++; return new Blob(['csv']); } }); await download;
  assert.equal(bodyCalls, 0); assert.equal(h.links.length, 0);
});

test('malformed 2xx registration and issuance responses retain the exact frozen command for retry', async () => {
  const h = harness(); h.get('schedule-kind').value = 'week'; h.get('schedule-first-from').value = '2026-12-14';
  h.setResponder(async () => ({})); await h.event('schedule-form');
  assert.match(h.text('reports-status'), /Unexpected registration.*reuse the exact request ID/);
  await h.event('schedule-form'); assert.equal(h.requests[0].body, h.requests[1].body);
  h.get('capture-id').value = other; h.setResponder(async () => []); await h.event('capture-load-form');
  h.setResponder(async () => ({})); await h.event('report-create-form');
  assert.match(h.text('reports-status'), /Unexpected report.*reuse the exact request ID/);
  await h.event('report-create-form');
  const posts = h.requests.filter(x => x.path === '/api/finance/reports'); assert.equal(posts.length, 2); assert.equal(posts[0].body, posts[1].body);
});

test('scope revocation during precommand refresh sends no POST and replaces Working with a permission message', async () => {
  const h = harness(); h.get('schedule-kind').value = 'week'; h.get('schedule-first-from').value = '2026-12-14';
  h.setRefresh(async () => h.setSession({ ...h.session(), scopes: ['finance:view'] }));
  await h.event('schedule-form');
  assert.equal(h.requests.filter(x => x.method === 'POST').length, 0);
  assert.match(h.text('reports-status'), /Session permissions changed.*disabled/);
  assert.doesNotMatch(h.text('reports-status'), /Working/);
  assert.equal(h.get('schedule-form').hidden, true); assert.equal(h.get('report-create').disabled, true);
});

test('ambiguous amendment survives same-identity authorization outage, recovery and capture reload with exact bytes', async () => {
  const h = harness(); h.get('capture-id').value = other;
  h.setResponder(async () => []); await h.event('capture-load-form');
  h.get('report-mode').value = 'amend'; h.get('report-previous-sha256').value = 'c'.repeat(64); h.get('report-reason').value = 'Corrected upstream source';
  h.setResponder(async () => { throw Object.assign(new Error('ambiguous report response'), { status: 503 }); });
  await h.event('report-create-form');
  const original = h.requests.find(x => x.method === 'POST').body;
  h.setRefresh(async () => { h.controller.suspend('authorization unavailable'); throw new Error('authorization unavailable'); });
  await h.event('report-create-form');
  assert.equal(h.requests.filter(x => x.method === 'POST').length, 1);
  assert.match(h.text('reports-status'), /authorization unavailable/);
  h.setSession(h.session()); h.setRefresh(async () => h.controller.sessionChanged(h.session()));
  h.setResponder(async () => []); await h.event('capture-load-form');
  h.setResponder(async () => { throw Object.assign(new Error('still ambiguous'), { status: 503 }); });
  await h.event('report-create-form');
  const posts = h.requests.filter(x => x.method === 'POST'); assert.equal(posts.length, 2); assert.equal(posts[1].body, original);
});
