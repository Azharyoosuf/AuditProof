import { connectWithMFA, mfaError } from '/mfa.mjs';
import { eventMatches, integrityState, parseEventData, readableError, shortHash } from '/helpers.mjs';
import { createFinanceConsole } from '/finance.mjs';
import { createReportsConsole } from '/reports.mjs';

const $ = id => document.getElementById(id);
const views = ['overview', 'events', 'imports', 'reconciliation', 'reports', 'verify', 'security'];
const labels = { reports: 'Reports', imports: 'Imports', reconciliation: 'Reconciliation', overview: 'Overview', events: 'Event ledger', verify: 'Verify & export', security: 'Security model' };
const state = { session: null, status: null, events: [], recentEvents: [], recentUnavailable: false, nextAfter: 0, hasMore: false, checkedAt: null, generation: 0, signingOut: false };
let notificationTimer;
let recentRequest = 0;
let statusRequest = 0;
async function refreshConsoleSession() {
  const generation = state.generation;
  try {
    const session = await api('/api/session');
    if (generation === state.generation) applySession(session);
  } catch (error) {
    if (generation === state.generation) { finance.suspend(error.message); reports.suspend(error.message); }
    throw error;
  }
}
const finance = createFinanceConsole({ api, getSession: () => state.session, refreshSession: refreshConsoleSession });
const reports = createReportsConsole({ api, getSession: () => state.session, refreshSession: refreshConsoleSession });

function notify(message, tone = 'good') {
  clearTimeout(notificationTimer);
  $('notification').textContent = message;
  $('notification').dataset.tone = tone;
  $('notification').hidden = false;
  notificationTimer = setTimeout(() => { $('notification').hidden = true; }, 9000);
}

async function api(path, options = {}) {
  const generation = state.generation;
  const headers = new Headers(options.headers);
  headers.set('Accept', 'application/json');
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json');
  if (options.method && !['GET', 'HEAD'].includes(options.method) && state.session?.csrf_token && !headers.has('X-CSRF-Token')) {
    headers.set('X-CSRF-Token', state.session.csrf_token);
  }
  let response;
  try {
    response = await fetch(path, { ...options, headers, credentials: 'same-origin', cache: 'no-store' });
  } catch {
    throw new Error('The server could not be reached. Check your connection and try again.');
  }
  if (!response.ok) {
    let body;
    try { body = await response.json(); } catch { body = null; }
    if (response.status === 401 && generation === state.generation && !(path === '/api/session' && options.method === 'POST')) clearSession();
    const error = new Error(readableError(body, `Request failed (${response.status}).`));
    error.status = response.status;
    throw error;
  }
  if (response.status === 204) return null;
  if (options.raw) return response;
  return response.json();
}

function node(tag, text, className) {
  const element = document.createElement(tag);
  if (text !== undefined) element.textContent = text;
  if (className) element.className = className;
  return element;
}

function date(value) {
  if (!value) return '—';
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? String(value) : parsed.toLocaleString(undefined, {
    year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit', timeZoneName: 'short',
  });
}

function number(value) {
  return typeof value === 'number' && Number.isFinite(value) ? value.toLocaleString() : '—';
}

function currentView() {
  const view = location.hash.slice(1);
  return views.includes(view) ? view : 'overview';
}

function route() {
  const view = currentView();
  const isPublic = view === 'security';
  for (const name of views) $('view-' + name).hidden = name !== view || (!state.session && !isPublic);
  $('connection').hidden = Boolean(state.session) || isPublic;
  document.querySelectorAll('[data-view]').forEach(link => {
    if (link.dataset.view === view) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  });
  $('breadcrumb').textContent = 'Workspace / ' + labels[view];
  document.title = 'Auditproof · ' + labels[view];
}

function applySession(session) {
  const previous = state.session;
  if (previous && (previous.tenant_id !== session.tenant_id || previous.principal_id !== session.principal_id || previous.kind !== session.kind || previous.role !== session.role)) clearSession();
  state.session = session;
  finance.sessionChanged(session);
  reports.sessionChanged(session);
  const label = session.principal_id ? session.principal_id + ' / ' + (session.roles || []).join(', ') : 'Legacy ' + session.role;
  $('tenant-label').textContent = session.tenant_id + ' / ' + label;
  $('connection-footer').textContent = 'Tenant ' + session.tenant_id;
  $('logout').hidden = false;
  $('open-append').hidden = !session.scopes?.includes('events:append');
  $('export').hidden = !session.scopes?.includes('evidence:export');
  route();
}

function clearSession() {
  state.generation++;
  state.session = null;
  finance.sessionChanged(null);
  reports.sessionChanged(null);
  state.status = null;
  state.events = [];
  state.recentEvents = [];
  state.recentUnavailable = false;
  state.nextAfter = 0;
  state.hasMore = false;
  state.checkedAt = null;
  $('tenant-label').textContent = 'Not connected';
  $('connection-footer').textContent = 'No ledger connection';
  $('logout').hidden = true;
  $('open-append').hidden = true;
  $('export').hidden = true;
  if ($('append-dialog').open) $('append-dialog').close();
  if ($('event-dialog').open) $('event-dialog').close();
  $('append-form').reset();
  $('append-error').textContent = '';
  $('event-details').replaceChildren();
  $('event-data').textContent = '';
  $('event-search').value = '';
  $('token').value = '';
  $('enrollment-ticket').value = '';
  clearTimeout(notificationTimer);
  $('notification').textContent = '';
  $('notification').hidden = true;
  renderStatus();
  renderEvents();
  renderRecent();
  route();
}

function renderStatus() {
  const result = integrityState(state.status);
  $('integrity-banner').dataset.tone = result.tone;
  $('integrity-title').textContent = result.label;
  $('integrity-summary').textContent = result.summary;
  $('verify-title').textContent = result.label;
  $('verify-summary').textContent = result.summary;
  const cp = state.status?.checkpoint;
  $('record-count').textContent = number(state.status?.record_count);
  $('coverage-count').textContent = number(cp?.record_count);
  $('unanchored-count').textContent = number(state.status?.unanchored_count);
  $('checkpoint-badge').textContent = result.label;
  $('checkpoint-badge').dataset.tone = result.tone;
  $('checkpoint-issued').textContent = date(cp?.issued_at);
  $('checkpoint-sequence').textContent = number(cp?.sequence);
  $('checkpoint-key').textContent = cp?.key_id || 'No checkpoint';
  $('checkpoint-root').textContent = shortHash(cp?.merkle_root);
  $('checkpoint-root').title = cp?.merkle_root || '';
  $('verified-count').textContent = number(state.status?.verification?.verified_count);
  $('chain-head').textContent = shortHash(state.status?.head_hash);
  $('chain-head').title = state.status?.head_hash || '';
  $('checked-at').textContent = state.checkedAt ? date(state.checkedAt) : 'Not checked';
}

function empty(container, title, description, table = false) {
  const wrapper = node(table ? 'tr' : 'div');
  const target = table ? node('td') : wrapper;
  if (table) { target.colSpan = 6; wrapper.append(target); }
  target.className = 'empty-state';
  target.append(node('strong', title), node('span', description));
  container.append(wrapper);
}

function eventDetails(event) {
  $('event-title').textContent = 'Event #' + event.sequence;
  $('event-details').replaceChildren();
  const details = [
    ['Tenant', event.tenant_id], ['Sequence', event.sequence], ['Event ID', event.id], ['Actor', event.actor],
    ['Action', event.action], ['Resource', event.resource], ['Recorded at', date(event.occurred_at)], ['Chain hash', event.hash_chain],
  ];
  for (const [label, value] of details) {
    const row = node('div');
    row.append(node('dt', label), node('dd', String(value ?? '—'), label === 'Chain hash' ? 'mono' : ''));
    $('event-details').append(row);
  }
  $('event-data').textContent = JSON.stringify(event.data, null, 2);
  $('event-dialog').showModal();
}

function renderEvents() {
  const filtered = state.events.filter(event => eventMatches(event, $('event-search').value));
  $('events-body').replaceChildren();
  for (const event of filtered) {
    const row = node('tr');
    row.append(node('td', '#' + event.sequence, 'sequence'));
    const action = node('td');
    action.append(node('strong', event.action), node('small', event.resource));
    const recordedAt = node('td', date(event.occurred_at));
    const hash = node('td', shortHash(event.hash_chain, 8), 'mono');
    hash.title = event.hash_chain;
    const details = node('td');
    const button = node('button', 'Inspect', 'text-button');
    button.setAttribute('aria-label', 'Inspect event ' + event.sequence);
    button.addEventListener('click', () => eventDetails(event));
    details.append(button);
    row.append(action, node('td', event.actor), recordedAt, hash, details);
    $('events-body').append(row);
  }
  if (!filtered.length) empty($('events-body'), state.events.length ? 'No matching events' : 'No events loaded', state.events.length ? 'Try a different filter.' : 'Append an event or refresh the connection.', true);
  $('events-count').textContent = filtered.length + ' shown / ' + state.events.length + ' loaded';
  $('load-more').hidden = !state.hasMore;
}

function renderRecent() {
  $('recent-events').replaceChildren();
  for (const event of state.recentEvents.slice().reverse()) {
    const row = node('div', undefined, 'recent-event');
    row.append(node('span', '◇', 'event-icon'));
    const text = node('div');
    text.append(node('strong', event.action), node('p', event.actor + ' · ' + event.resource));
    const time = node('time', date(event.occurred_at));
    time.dateTime = event.occurred_at;
    row.append(text, time);
    $('recent-events').append(row);
  }
  if (state.recentUnavailable) empty($('recent-events'), 'Recent events unavailable', 'Refresh to try again.');
  else if (!state.recentEvents.length) empty($('recent-events'), 'Your audit history starts here', 'Recorded events appear here after your first append.');
}

async function loadRecent() {
  const generation = state.generation;
  const request = ++recentRequest;
  const current = () => generation === state.generation && request === recentRequest;
  try {
    const status = await loadStatus();
    if (!current() || !status) return;
    if (!Number.isSafeInteger(status?.record_count) || status.record_count < 0) throw new Error('Recent events are unavailable.');
    // Fetch the newest five at the observed count without draining older pages.
    const after = Math.max(0, status.record_count - 5);
    const result = await api('/api/events?after=' + after + '&limit=5');
    if (!current()) return;
    state.recentEvents = result.events || [];
    state.recentUnavailable = false;
    renderRecent();
  } catch (error) {
    if (current()) {
      state.recentEvents = [];
      state.recentUnavailable = true;
      renderRecent();
    }
    throw error;
  }
}

async function loadEvents(reset = true) {
  const generation = state.generation;
  const after = reset ? 0 : state.nextAfter;
  const result = await api('/api/events?after=' + encodeURIComponent(after) + '&limit=100');
  if (generation !== state.generation) return;
  const incoming = result.events || [];
  state.events = reset ? incoming : [...state.events, ...incoming];
  state.nextAfter = result.next_after ?? incoming.at(-1)?.sequence ?? after;
  state.hasMore = incoming.length === 100 && state.nextAfter > after;
  renderEvents();
}

async function loadStatus(verify = false) {
  const generation = state.generation;
  const request = ++statusRequest;
  const current = () => generation === state.generation && request === statusRequest;
  try {
    const status = await api(verify ? '/api/verify' : '/api/status');
    if (!current()) return;
    state.status = status;
    state.checkedAt = new Date().toISOString();
    renderStatus();
    return status;
  } catch (error) {
    if (current()) {
      state.status = { unavailable: true, error_message: error.message };
      state.checkedAt = null;
      renderStatus();
    }
    throw error;
  }
}

async function refresh() {
  if (state.session) {
    const generation = state.generation;
    try {
      const session = await api('/api/session');
      if (generation !== state.generation) return;
      applySession(session);
    } catch (error) {
      if (generation === state.generation) {
        state.status = { unavailable: true, error_message: error.message };
        state.checkedAt = null;
        state.recentEvents = [];
        state.recentUnavailable = true;
        finance.suspend(error.message);
        reports.suspend(error.message);
        $('open-append').hidden = true;
        $('export').hidden = true;
        renderStatus();
        renderRecent();
      }
      notify(error.message, 'danger');
      return;
    }
  }
  const results = await Promise.allSettled([loadRecent(), loadEvents()]);
  for (const result of results) if (result.status === 'rejected') notify(result.reason.message, 'danger');
}

async function busy(button, work) {
  button.disabled = true;
  button.setAttribute('aria-busy', 'true');
  try { await work(); }
  finally { button.disabled = false; button.removeAttribute('aria-busy'); }
}

$('login-form').addEventListener('submit', async event => {
  event.preventDefault();
  if (state.signingOut || $('login-submit').disabled) return;
  $('login-error').textContent = '';
  const token = $('token').value;
  const enrollmentTicket = $('enrollment-ticket').value;
  $('token').value = '';
  $('enrollment-ticket').value = '';
  $('token').disabled = true;
  $('enrollment-ticket').disabled = true;
  await busy($('login-submit'), async () => {
    try {
      const session = await connectWithMFA({ api, token, enrollmentTicket, onPrompt: enrolling => {
        $('login-progress').textContent = enrolling ? 'Follow your browser’s instructions to enroll a passkey. Sign-in verification follows enrollment.' : 'Verify with your passkey to finish connecting.';
      } });
      state.generation++;
      applySession(session);
      await refresh();
    } catch (error) {
      $('login-error').textContent = mfaError(error);
    } finally {
      $('token').value = '';
      $('enrollment-ticket').value = '';
      $('token').disabled = false;
      $('enrollment-ticket').disabled = false;
      $('login-progress').textContent = '';
      if (!state.session) $('token').focus();
    }
  });
});

$('logout').addEventListener('click', async event => {
  state.signingOut = true;
  // Capture the current CSRF credential before clearing local authority.
  const request = api('/api/session', { method: 'DELETE' });
  clearSession();
  $('login-submit').disabled = true;
  await busy(event.currentTarget, async () => {
    try { await request; }
    catch (error) { notify('Server sign-out could not be confirmed. ' + error.message, 'danger'); }
    finally { state.signingOut = false; $('login-submit').disabled = false; }
  });
});

$('skip-to-content').addEventListener('click', event => {
  event.preventDefault();
  $('main').focus();
});

$('refresh').addEventListener('click', event => busy(event.currentTarget, refresh));
$('verify-now').addEventListener('click', event => busy(event.currentTarget, async () => {
  try {
    await loadStatus(true);
    const result = integrityState(state.status);
    notify(result.label + '. ' + result.summary, result.tone);
  } catch (error) { notify(error.message, 'danger'); }
}));
$('event-search').addEventListener('input', renderEvents);
$('load-more').addEventListener('click', event => busy(event.currentTarget, async () => {
  try { await loadEvents(false); } catch (error) { notify(error.message, 'danger'); }
}));

$('open-append').addEventListener('click', () => {
  $('append-error').textContent = '';
  $('append-dialog').showModal();
});
for (const id of ['close-append', 'cancel-append']) $(id).addEventListener('click', () => $('append-dialog').close());
$('close-event').addEventListener('click', () => $('event-dialog').close());
$('append-form').addEventListener('submit', async event => {
  event.preventDefault();
  const generation = state.generation;
  $('append-error').textContent = '';
  await busy(event.submitter, async () => {
    try {
      const fields = new FormData(event.currentTarget);
      const payload = {
        actor: String(fields.get('actor')).trim(), action: String(fields.get('action')).trim(),
        resource: String(fields.get('resource')).trim(),
      };
      const data = parseEventData(String(fields.get('data')));
      const id = String(fields.get('id')).trim();
      if (id) payload.id = id;
      const body = JSON.stringify(payload).slice(0, -1) + ',"data":' + data + '}';
      const recorded = await api('/api/events', { method: 'POST', body });
      if (generation !== state.generation) return;
      $('append-dialog').close();
      $('append-form').reset();
      notify('Event #' + recorded.sequence + ' committed. Publication and retention are verified separately.');
      await refresh();
    } catch (error) { if (generation === state.generation) $('append-error').textContent = error.message; }
  });
});

$('export').addEventListener('click', event => busy(event.currentTarget, async () => {
  const generation = state.generation;
  const current = () => generation === state.generation && !state.signingOut && state.session?.scopes?.includes('evidence:export');
  try {
    if (!current()) return;
    const response = await api('/api/export', { raw: true });
    if (!current()) return;
    const blob = await response.blob();
    if (!current()) return;
    await refreshConsoleSession();
    if (!current()) return;
    const url = URL.createObjectURL(blob);
    const link = node('a');
    link.href = url;
    link.download = 'auditproof-evidence-' + new Date().toISOString().slice(0, 10) + '.json';
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    notify('Evidence downloaded. Verify it with your independently trusted verification keys.');
  } catch (error) { if (generation === state.generation) notify(error.message, 'danger'); }
}));

window.addEventListener('hashchange', route);
route();
renderStatus();
renderEvents();
renderRecent();
try {
  const session = await api('/api/session');
  applySession(session);
  await refresh();
} catch (error) {
  // A new browser normally has no session. Unexpected outages stay visible.
  if (!/401|unauthorized|authentication|session|credential/i.test(error.message)) notify(error.message, 'danger');
}
