import test from 'node:test';
import assert from 'node:assert/strict';
import { boundedRows, canFinalize, commandFor, formatPaise, identityKey, validID } from './public/finance-helpers.mjs';

test('paise formatting preserves exact large, signed and zero decimal amounts', () => {
  assert.equal(formatPaise('9099999999999909'), '90999999999999.09 INR');
  assert.equal(formatPaise('-9007199254740993'), '-90071992547409.93 INR');
  assert.equal(formatPaise('0'), '0.00 INR');
  assert.equal(formatPaise('1'), '0.01 INR');
  assert.equal(formatPaise('100'), '1.00 INR');
  for (const bad of [null, 9007199254740992, '1.00', '1e9', '<svg>']) assert.equal(formatPaise(bad), '—');
});

test('finalization requires valid, unexpired digest-bound stage, not accepted state', () => {
  const now = Date.parse('2026-12-11T00:00:00Z');
  const stage = { preview: { valid: true }, manifest_sha256: 'a'.repeat(64), expires_at: '2026-12-11T01:00:00Z' };
  assert.equal(canFinalize(stage, now), true);
  for (const changed of [{ preview: { valid: false } }, { manifest_sha256: '' }, { manifest_sha256: 'A'.repeat(64) }, { expires_at: 'invalid' }, { expires_at: '2026-12-11T00:00:00Z' }, { finalized: { id: 'accepted' } }]) assert.equal(canFinalize({ ...stage, ...changed }, now), false);
});

test('logical command preserves exact payload and request ID on ambiguous retry; changed input starts a command', () => {
  const payload = { expected_review_sha256: 'b'.repeat(64), reason: '<script>exact text</script>' };
  const first = commandFor(null, JSON.stringify(payload), payload, () => 'request-one');
  const retry = commandFor(first, JSON.stringify(payload), { reason: 'must not replace frozen payload' }, () => 'request-two');
  assert.equal(retry, first);
  assert.equal(retry.payload, payload);
  assert.equal(retry.requestID, 'request-one');
  const changed = commandFor(first, 'changed-head', payload, () => 'request-two');
  assert.notEqual(changed, first); assert.equal(changed.requestID, 'request-two');
});

test('identity keys ignore refreshed capabilities but distinguish tenant/principal/kind', () => {
  const s = { tenant_id: 'tenant', principal_id: 'one', kind: 'human', scopes: ['finance:view'] };
  assert.equal(identityKey(s), identityKey({ ...s, scopes: ['finance:import'] }));
  for (const changed of [{ principal_id: 'two' }, { tenant_id: 'other' }, { kind: 'machine' }]) assert.notEqual(identityKey(s), identityKey({ ...s, ...changed }));
  assert.notEqual(identityKey(s), identityKey(null));
});

test('bounded tables and UUID checks do not trust supplied display strings', () => {
  const rows = Array.from({ length: 123 }, (_, ordinal) => ({ ordinal }));
  const result = boundedRows(rows);
  assert.equal(result.shown, 100); assert.equal(result.total, 123); assert.equal(rows.length, 123);
  assert.equal(validID('10000000-0000-0000-0000-000000000001'), true);
  for (const bad of ['00000000-0000-0000-0000-000000000000', '<img onerror=alert(1)>', '10000000-0000-0000-0000-00000000000F', '']) assert.equal(validID(bad), false);
});

// Exercise the actual controller separately from real-browser/API verification.
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import * as financeHelpers from './public/finance-helpers.mjs';
const controllerSource = await readFile(new URL('./public/finance.mjs', import.meta.url), 'utf8');

async function controllerHarness() {
  class Element {
    value = ''; checked = false; disabled = false; hidden = false; dataset = {}; children = []; listeners = new Map(); options = []; textContent = '';
    constructor(tag = '') { this.tag = tag; }
    get selectedOptions() { return this.options.filter(x => x.value === this.value); }
    addEventListener(name, handler) { this.listeners.set(name, handler); }
    append(...nodes) { this.children.push(...nodes); if (this.tag === 'select') this.options.push(...nodes); }
    replaceChildren(...nodes) { this.children = []; this.options = []; this.append(...nodes); }
    setAttribute() {}
    querySelectorAll() { return []; }
    reset() {}
  }
  const elements = new Map(), get = id => {
    if (!elements.has(id)) elements.set(id, new Element(['review-kind', 'review-target', 'proposal-id', 'review-decision'].includes(id) ? 'select' : ''));
    return elements.get(id);
  };
  class Option extends Element { constructor(text, value) { super('option'); this.textContent = text; this.value = value; } }
  for (const v of ['proposal', 'note', 'disposition']) get('review-kind').append(new Option(v, v));
  get('review-kind').value = 'proposal';
  get('review-decision').value = 'reviewed';
  const session = principal => ({ tenant_id: 'tenant', principal_id: principal, kind: 'human', scopes: ['view', 'propose', 'review', 'approve', 'import', 'run'].map(s => 'finance:' + s) });
  let currentSession = session('one'), controller;
  const requests = [];
  const id = '10000000-0000-0000-0000-000000000001';
  const run = { run: { id, principal_id: 'maker', rows: [] }, summary: {}, reviews: [], review_targets: [{ source_type: 'invoice', ordinal: 1 }], review_head_sha256: '', approved: false, unresolved_count: 1 };
  let post = async () => ({ id });
  let readFailure = null;
  let readResponse = null;
  let refreshFailure = null;
  const api = async (path, options = {}) => {
    requests.push({ path, ...options });
    if (options.method === 'POST') return post(path, options);
    if (readFailure) throw readFailure;
    if (readResponse) return readResponse(path);
    return structuredClone(run);
  };
  const context = vm.createContext({ financeHelpers, document: { getElementById: get, createElement: tag => new Element(tag) }, Option, FormData, crypto: { randomUUID: (() => { let n = 0; return () => 'command-' + ++n; })() }, setTimeout: () => 1, clearTimeout() {} });
  const source = controllerSource.replace(/^import .*;\n/, 'const { boundedRows, canFinalize, commandFor, formatPaise, identityKey, validID } = financeHelpers;\n').replace('export function createFinanceConsole', 'function createFinanceConsole');
  vm.runInContext(source + '\nglobalThis.create = createFinanceConsole;', context);
  controller = context.create({ api, getSession: () => currentSession, refreshSession: async () => {
    if (refreshFailure) { controller.suspend(refreshFailure.message); throw refreshFailure; }
    controller.sessionChanged(currentSession);
  } });
  controller.sessionChanged(currentSession);
  const submit = id => get(id).listeners.get('submit')({ preventDefault() {} });
  const load = async () => { get('run-id').value = id; await submit('run-load-form'); };
  return { get, requests, submit, load, controller, run, failRefresh: error => { refreshFailure = error; }, setRead: handler => { readResponse = handler; }, logout: () => { currentSession = null; controller.sessionChanged(null); }, failReads: error => { readFailure = error; }, setPost: handler => { post = handler; }, switchIdentity: principal => { currentSession = session(principal); controller.sessionChanged(currentSession); } };
}

const unavailable = () => Object.assign(new Error('unavailable'), { status: 503 });

test('actual review and approval controllers reuse exact command after ambiguous server response', async () => {
  for (const kind of ['review', 'approval']) {
    const h = await controllerHarness(); await h.load();
    h.get(kind + '-reason').value = 'Reason <script>literal</script>';
    if (kind === 'approval') h.get('approval-confirm').checked = true;
    h.setPost(async () => { throw unavailable(); });
    await h.submit(kind + '-form');
    const first = h.requests.filter(r => r.method === 'POST').at(-1);
    assert.ok(first, kind + ' command sent despite unresolved1; server enforces eligibility');
    assert.equal(h.get('run-panel').hidden, false);
    assert.equal(h.get(kind + '-submit').disabled, false);
    await h.submit(kind + '-form');
    const second = h.requests.filter(r => r.method === 'POST').at(-1);
    assert.equal(second.body, first.body);
    assert.equal(second.path, first.path);
    assert.equal(JSON.parse(second.body).reason, 'Reason <script>literal</script>');
  }
});

test('old-session success or forbidden cannot clear or suspend a replacement-session retry command', async () => {
  for (const forbidden of [false, true]) {
    const h = await controllerHarness(); await h.load();
    h.get('review-reason').value = 'old identity';
    let resolve, reject;
    h.setPost(() => new Promise((yes, no) => { resolve = yes; reject = no; }));
    const oldRequest = h.submit('review-form');
    // Let the session refresh and POST start before replacing the identity.
    for (let i = 0; i < 5; i++) await Promise.resolve();
    h.switchIdentity('two'); await h.load();
    h.get('review-reason').value = 'new identity';
    h.setPost(async () => { throw unavailable(); });
    await h.submit('review-form');
    const newBody = h.requests.filter(r => r.method === 'POST').at(-1).body;
    if (forbidden) reject(Object.assign(new Error('forbidden'), { status: 403 })); else resolve({ id: 'accepted-old' });
    await oldRequest;
    assert.equal(h.get('review-submit').disabled, false);
    await h.submit('review-form');
    assert.equal(h.requests.filter(r => r.method === 'POST').at(-1).body, newBody);
  }
});

test('conflict and failed run reads discard actionable state', async () => {
  const h = await controllerHarness(); await h.load();
  h.get('review-reason').value = 'reason';
  h.setPost(async () => { throw Object.assign(new Error('conflict'), { status: 409 }); });
  await h.submit('review-form');
  assert.equal(h.get('run-panel').hidden, true);
  assert.equal(h.get('review-submit').disabled, true);
  await h.load();
  h.failReads(unavailable());
  await h.load();
  assert.equal(h.get('run-panel').hidden, true);
  assert.equal(h.get('review-submit').disabled, true);
});


test('an approved run permits follow-up review and reloads the server approval state', async () => {
  const h = await controllerHarness(); h.run.approved = true; await h.load();
  assert.equal(h.get('review-submit').disabled, false);
  assert.equal(h.get('approval-submit').disabled, true);
  h.get('review-kind').value = 'note'; h.get('review-reason').value = 'Follow-up information';
  h.setPost(async () => { h.run.approved = false; h.run.review_head_sha256 = 'c'.repeat(64); return { id: 'review-id' }; });
  await h.submit('review-form');
  assert.equal(h.requests.filter(r => r.method === 'POST').length, 1);
  assert.ok(h.requests.at(-1).path.includes('/runs/'));
  assert.equal(h.get('run-panel').hidden, false);
  assert.equal(h.get('run-result').children[0].children.find(row => row.children[0].textContent === 'Approval').children[1].textContent, 'Not approved');
});


test('a pending run read cannot restore sensitive state after logout', async () => {
  const h = await controllerHarness(); await h.load();
  let resolve;
  h.setRead(() => new Promise(yes => { resolve = yes; }));
  const pending = h.load();
  for (let i = 0; i < 5; i++) await Promise.resolve();
  assert.equal(typeof resolve, 'function');
  h.logout(); resolve(structuredClone(h.run)); await pending;
  assert.equal(h.get('run-result').children.length, 0);
  assert.equal(h.get('run-panel').hidden, true);
  assert.equal(h.get('review-submit').disabled, true);
  assert.equal(h.get('approval-submit').disabled, true);
});

test('changing selected file or kind invalidates a loaded stage and digest confirmation', async () => {
  const h = await controllerHarness();
  const id = '10000000-0000-0000-0000-000000000002';
  h.setRead(async () => ({ id, source_type: 'invoice', filename: '<script>literal.csv', manifest_sha256: 'd'.repeat(64), original_sha256: 'e'.repeat(64), expires_at: new Date(Date.now() + 60000).toISOString(), preview: { valid: true, rows: [], errors: [], row_count: 0, duplicate_count: 0, error_count: 0, total_paise: '0' } }));
  for (const field of ['import-file', 'import-kind']) {
    h.get('stage-id').value = id; await h.submit('stage-load-form');
    h.get('digest-confirm').checked = true;
    h.get('digest-confirm').listeners.get('change')();
    assert.equal(h.get('finalize-submit').disabled, false);
    h.get(field).listeners.get('change')();
    assert.equal(h.get('digest-confirm').checked, false);
    assert.equal(h.get('finalize-submit').disabled, true);
    assert.equal(h.get('import-preview').children.length, 0);
    assert.equal(h.get('stage-panel').hidden, true);
  }
});


test('pre-command session refresh failure shows error, disables actions and sends no mutation', async () => {
  const h = await controllerHarness(); await h.load();
  h.get('review-reason').value = 'A reason';
  h.failRefresh(Object.assign(new Error('session capabilities unavailable <script>literal</script>'), { status: 503 }));
  await h.submit('review-form');
  assert.equal(h.requests.filter(r => r.method === 'POST').length, 0);
  for (const id of ['import-status', 'run-status']) {
    assert.match(h.get(id).textContent, /session capabilities unavailable <script>literal<\/script>/);
    assert.match(h.get(id).textContent, /Actions are disabled/);
    assert.doesNotMatch(h.get(id).textContent, /Working/);
    assert.equal(h.get(id).dataset.tone, 'danger');
  }
  for (const id of ['review-submit', 'approval-submit', 'finalize-submit', 'stage-submit', 'run-create']) assert.equal(h.get(id).disabled, true);
});

test('same-identity permission outage preserves exact ambiguous command until capabilities refresh', async () => {
  for (const kind of ['review', 'approval']) {
    const h = await controllerHarness(); await h.load();
    h.get(kind + '-reason').value = 'Exact retry reason';
    if (kind === 'approval') h.get('approval-confirm').checked = true;
    h.setPost(async () => { throw unavailable(); });
    await h.submit(kind + '-form');
    const first = h.requests.filter(r => r.method === 'POST').at(-1);
    h.failRefresh(Object.assign(new Error('session unavailable'), { status: 503 }));
    await h.submit(kind + '-form');
    assert.equal(h.requests.filter(r => r.method === 'POST').length, 1);
    assert.equal(h.get(kind + '-submit').disabled, true);
    // The operator refreshes the same identity after the temporary outage.
    h.failRefresh(null); h.switchIdentity('one');
    assert.equal(h.get(kind + '-submit').disabled, false);
    await h.submit(kind + '-form');
    assert.equal(h.requests.filter(r => r.method === 'POST').at(-1).body, first.body);
  }
});
