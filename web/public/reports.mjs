import { boundedRows, commandFor, formatPaise, identityKey, validID } from '/finance-helpers.mjs';
import { integrityState } from '/helpers.mjs';

export function createReportsConsole({ api, getSession, refreshSession }) {
  const $ = id => document.getElementById(id);
  const node = (tag, text) => {
    const el = document.createElement(tag);
    if (text !== undefined) el.textContent = String(text ?? 'Unavailable');
    return el;
  };
  let generation = 0, selection = 0, sessionKey = '', scopesKey = '', suspended = false, pending = false;
  let capture = '', report = null;
  const commands = new Map(), urls = new Set();
  const forms = ['schedule-form', 'schedule-load-form', 'capture-tick-form', 'capture-load-form', 'report-create-form', 'report-load-form', 'issue-tick-form', 'report-export-form', 'run-export-form'];
  const has = scope => !suspended && Boolean(getSession()?.scopes?.includes('finance:' + scope));
  function status(message = '', error = false) {
    $('reports-status').textContent = message;
    $('reports-status').dataset.tone = error ? 'danger' : '';
  }
  function controls() {
    const grants = { 'schedule-form': 'schedule', 'schedule-load-form': 'view', 'capture-tick-form': 'schedule', 'capture-load-form': 'view', 'report-create-form': 'report', 'report-load-form': 'view', 'issue-tick-form': 'report', 'report-export-form': 'export', 'run-export-form': 'export' };
    for (const id of forms) {
      const allowed = has(grants[id]);
      $(id).hidden = !allowed;
      $(id).setAttribute('aria-busy', String(pending));
      for (const input of $(id).querySelectorAll('input, select, textarea, button')) input.disabled = pending || !allowed;
    }
    $('report-create').disabled = pending || !has('report') || !capture;
    $('report-reason').required = $('report-mode').value === 'amend';
    $('report-previous-sha256').required = $('report-mode').value === 'amend';
    $('schedules-load').disabled = pending || !has('view');
    $('report-status-refresh').disabled = pending || suspended || !getSession();
  }
  function invalidate() { selection++; capture = ''; report = null; $('report-result').replaceChildren(); controls(); }
  function clear() {
    generation++; selection++; pending = false; suspended = false; capture = ''; report = null; commands.clear();
    for (const url of urls) URL.revokeObjectURL(url);
    urls.clear();
    for (const id of forms) $(id).reset();
    for (const id of ['schedules-result', 'captures-result', 'reports-history', 'report-result']) $(id).replaceChildren();
    $('reports-ledger-status').textContent = 'Publication status not checked.'; status(); controls();
  }
  function suspend(message = 'Session permissions are unavailable.') {
    generation++; selection++; pending = false; suspended = true;
    capture = ''; report = null;
    $('report-result').replaceChildren();
    $('reports-ledger-status').textContent = 'Publication status unavailable. Refresh to check again.';
    status(message + ' Actions disabled; unchanged registration/issuance retries retain their request ID.', true); controls();
  }
  function sessionChanged(session) {
    const key = identityKey(session), scopes = JSON.stringify(session?.scopes || []);
    if (key !== sessionKey) { sessionKey = key; clear(); }
    else if (scopes !== scopesKey) {
      generation++; selection++; pending = false; capture = ''; report = null;
      for (const id of ['schedules-result', 'captures-result', 'reports-history', 'report-result']) $(id).replaceChildren();
      $('reports-ledger-status').textContent = 'Permissions changed; publication status must be checked again.';
      status('Session permissions changed. Unavailable actions are disabled; reload the selected history before acting.', true);
    }
    scopesKey = scopes; suspended = false; controls();
  }
  const idValue = id => { const value = $(id).value.trim(); if (!validID(value)) throw new Error('Enter a valid lowercase UUID.'); return value; };
  const list = value => { if (value === null) return []; if (!Array.isArray(value)) throw new Error('Unexpected history response. Reload before acting.'); return value; };
  function table(id, title, values, columns, limit = 100) {
    const box = $(id); box.replaceChildren(node('h3', title));
    const rows = boundedRows(values, limit);
    box.append(node('p', `${rows.shown} shown / ${rows.total} total${rows.shown < rows.total ? ` · truncated to first ${limit} rows` : ''}`));
    const wrap = node('div'); wrap.className = 'table-scroll'; wrap.tabIndex = 0;
    wrap.setAttribute('role', 'region'); wrap.setAttribute('aria-label', title);
    const t = node('table'), head = node('thead'), hr = node('tr'), body = node('tbody');
    for (const [label] of columns) { const th = node('th', label); th.scope = 'col'; hr.append(th); }
    head.append(hr);
    for (const row of rows.rows) { const tr = node('tr'); for (const [, value] of columns) tr.append(node('td', value(row))); body.append(tr); }
    if (!rows.shown) { const tr = node('tr'), td = node('td', 'No rows.'); td.colSpan = columns.length; tr.append(td); body.append(tr); }
    t.append(head, body); wrap.append(t); box.append(wrap);
  }
  function detail(box, entries) {
    const dl = node('dl'); dl.className = 'detail-list';
    for (const [label, value] of entries) { const row = node('div'); row.append(node('dt', label), node('dd', value)); dl.append(row); }
    box.append(dl);
  }
  function renderReport(value) {
    const r = value?.report;
    if (!r || !validID(r.id) || !validID(r.capture_id)) throw new Error('Unexpected report response. Reload before acting.');
    report = value; capture = r.capture_id;
    $('report-id').value = r.id; $('report-export-id').value = r.id; $('capture-id').value = r.capture_id;
    $('report-previous-sha256').value = value.manifest_sha256 || '';
    const box = $('report-result'); box.replaceChildren();
    const p = r.period || {}, s = r.selection || {};
    detail(box, [['Report ID', r.id], ['Capture ID', r.capture_id], ['Version', r.version], ['Manifest SHA256', value.manifest_sha256], ['Previous report', r.previous_id || 'None · initial report'], ['Previous SHA256', r.previous_sha256 || 'None'], ['Amendment reason', r.reason || 'None · initial report'], ['Issued at', r.issued_at], ['Issued by', r.principal_id], ['Period [from, to)', `${p.from} → ${p.to}`], ['Period kind / timezone', `${p.kind} / ${p.timezone}`], ['Payments before (exclusive)', p.payments_before], ['Nominal close', p.close_at], ['Actually captured at', s.captured_at], ['Watermark sequence', s.watermark_sequence], ['Watermark hash', s.watermark_hash || 'Empty prefix'], ['Invoice source / SHA256', `${s.invoice_source_id || 'Unavailable'} / ${s.invoice_manifest_sha256 || 'Unavailable'}`], ['Payment source / SHA256', `${s.payment_source_id || 'Unavailable'} / ${s.payment_manifest_sha256 || 'Unavailable'}`], ['Computation status', r.status], ['Business approval', 'Unapproved · independent of run approval and publication'], ['Review status', r.review_status], ['Exceptions', r.exception_count ?? 'Unavailable']]);
    if (!r.summary) box.append(node('p', 'Totals unavailable · missing inputs are not a zero balance.'));
    else detail(box, ['due_paise', 'applied_paise', 'variance_paise', 'positive_variance_paise', 'overpayment_paise'].map(key => [key, `${formatPaise(r.summary[key])} (${r.summary[key] ?? 'Unavailable'} paise)`]));
    const rows = node('div'); rows.id = 'report-rows'; box.append(rows);
    table('report-rows', 'Frozen report rows', r.run?.rows || [], [['Source', x => x.source_type], ['Ordinal', x => x.ordinal], ['Status', x => x.status], ['Due', x => formatPaise(x.due_paise)], ['Applied', x => formatPaise(x.applied_paise)], ['Variance', x => formatPaise(x.variance_paise)], ['Flags', x => (x.flags || []).join(', ') || 'None']]);
    controls();
  }
  async function fresh(scope, token) {
    await refreshSession();
    if (token !== generation || (scope && !has(scope)) || suspended || !getSession()) throw new Error('Session or permissions changed. Reload before acting.');
  }
  async function work(scope, action, kind = 'read') {
    if (pending || suspended) return;
    const token = generation, version = selection;
    pending = true; controls(); status('Working…');
    const current = () => token === generation && version === selection;
    try { await fresh(scope, token); if (current()) await action(current); }
    catch (error) {
      if (current()) {
        if (kind === 'read' || (error.status && error.status < 500 && kind !== 'download')) invalidate();
        const ambiguous = !error.status || error.status >= 500;
        const suffix = kind === 'tick' && ambiguous ? ' Outcome unknown. Inspect durable capture/report history before deliberately advancing again; a tick is not a replayable batch. No automatic retry was made.' : kind === 'command' && ambiguous ? ' Outcome may be unknown. Retry unchanged inputs to reuse the exact request ID.' : '';
        status(error.message + (kind === 'download' && error.status === 409 ? (/pending_publication|pending publication/i.test(error.message) ? ' Evidence pending publication. Have the operator publish and retain the required commitment, then refresh status and download again. No file was created.' : ' Evidence unavailable: current trust or evidence validation failed. Refresh status and resolve the reported failure before downloading. No file was created.') : '') + suffix, true);
        if (error.status === 403) suspend(error.message);
      }
    } finally { if (token === generation) { pending = false; controls(); } }
  }
  async function send(name, path, payload, current) {
    const c = commandFor(commands.get(name), JSON.stringify(payload), payload); commands.set(name, c);
    try {
      const value = await api(path, { method: 'POST', body: JSON.stringify({ ...c.payload, request_id: c.requestID }) });
      return { value, command: c };
    } catch (error) { if (current() && error.status && error.status < 500 && commands.get(name) === c) commands.delete(name); throw error; }
  }
  const submit = (id, scope, action, kind) => $(id).addEventListener('submit', event => { event.preventDefault(); return work(scope, action, kind); });
  $('schedules-load').addEventListener('click', () => work('view', async current => {
    $('schedules-result').replaceChildren();
    const values = list(await api('/api/finance/schedules'));
    if (!current()) return;
    table('schedules-result', 'Immutable schedules', values, [['Schedule ID', x => x.id], ['Kind', x => x.kind], ['Timezone', x => x.timezone], ['Anchor', x => x.anchor || 'None'], ['First from', x => x.first_from], ['Registered at', x => x.created_at]]);
    status('Schedule history loaded. Each series remains independent.');
  }));
  submit('schedule-form', 'schedule', async current => {
    const payload = { kind: $('schedule-kind').value, timezone: $('schedule-timezone').value.trim(), anchor: $('schedule-anchor').value, first_from: $('schedule-first-from').value };
    const { value, command } = await send('schedule', '/api/finance/schedules', payload, current);
    if (!current()) return;
    if (!validID(value?.schedule?.id)) throw new Error('Unexpected registration response. Inspect schedule history.');
    $('schedule-id').value = value.schedule.id;
    if (commands.get('schedule') === command) commands.delete('schedule');
    status(`${value.replay ? 'Replayed' : 'Registered'} immutable schedule ${value.schedule.id}. Load its capture history separately.`);
  }, 'command');
  const captureColumns = [['Capture ID', x => x.id], ['Period [from, to)', x => `${x.from} → ${x.to}`], ['Nominal close', x => x.close_at], ['Captured at', x => x.captured_at], ['Missing inputs', x => String(x.missing_input)], ['Watermark', x => `${x.watermark_sequence} / ${x.watermark_hash || 'empty'}`], ['Invoice source / digest', x => `${x.invoice_source_id || 'Unavailable'} / ${x.invoice_manifest_sha256 || 'Unavailable'}`], ['Payment source / digest', x => `${x.payment_source_id || 'Unavailable'} / ${x.payment_manifest_sha256 || 'Unavailable'}`]];
  submit('schedule-load-form', 'view', async current => {
    const id = idValue('schedule-id'); $('captures-result').replaceChildren(); capture = ''; report = null;
    // This read owns the newly invalidated selection.
    const token = generation, version = selection;
    const values = list(await api(`/api/finance/schedules/${id}/captures`));
    if (token !== generation || version !== selection) return;
    table('captures-result', 'Frozen captures', values, captureColumns); status('Capture history loaded. Copy a known capture ID to inspect report versions.');
  });
  submit('capture-load-form', 'view', async current => {
    const id = idValue('capture-id'); capture = ''; report = null; $('report-result').replaceChildren(); $('reports-history').replaceChildren();
    const values = list(await api(`/api/finance/captures/${id}/reports`));
    if (!current()) return;
    capture = id;
    table('reports-history', 'Report versions · historical selection', values, [['Report ID', x => x.report?.id], ['Version', x => x.report?.version], ['Issued at', x => x.report?.issued_at], ['Status', x => x.report?.status], ['Review', x => x.report?.review_status], ['Manifest SHA256', x => x.manifest_sha256], ['Previous SHA256', x => x.report?.previous_sha256 || 'None'], ['Reason', x => x.report?.reason || 'Initial']], 20);
    status('Report history loaded. Loading a historical version does not establish latest state.');
  });
  submit('report-load-form', 'view', async current => {
    const id = idValue('report-id'); capture = ''; report = null; $('report-result').replaceChildren();
    const value = await api(`/api/finance/reports/${id}`);
    if (current()) { renderReport(value); status('Historical report loaded. Committed selection; publication is a separate check.'); }
  });
  submit('report-create-form', 'report', async current => {
    if (!capture || capture !== idValue('capture-id')) throw new Error('Load the capture history or a report before issuing.');
    const amend = $('report-mode').value === 'amend';
    const previous = amend ? $('report-previous-sha256').value.trim() : '', reason = amend ? $('report-reason').value.trim() : '';
    if (amend && (!/^[a-f0-9]{64}$/.test(previous) || !reason)) throw new Error('Amendment requires an exact predecessor SHA256 and a reason.');
    const { value, command } = await send('report', '/api/finance/reports', { capture_id: capture, expected_previous_sha256: previous, reason }, current);
    if (current()) { renderReport(value); if (commands.get('report') === command) commands.delete('report'); status(`${value.replay ? 'Replayed' : 'Issued'} historical report ${value.report.id}. Unapproved; publication not checked.`); }
  }, 'command');
  for (const [form, scope, input, path, target, title, columns] of [
    ['capture-tick-form', 'schedule', 'capture-limit', () => `/api/finance/schedules/${idValue('schedule-id')}/capture`, 'captures-result', 'Captured by this tick', captureColumns],
    ['issue-tick-form', 'report', 'issue-limit', () => '/api/finance/reports/issue-due', 'reports-history', 'Issued by this tick', [['Report ID', x => x.id], ['Manifest SHA256', x => x.manifest_sha256], ['Replay', x => String(x.replay)]]],
  ]) submit(form, scope, async current => {
    const limit = Number($(input).value);
    if (!Number.isInteger(limit) || limit < 1 || limit > 10) throw new Error('Tick limit must be 1–10.');
    const values = list(await api(path(), { method: 'POST', body: JSON.stringify({ limit }) }));
    if (current()) { table(target, title, values, columns); status('Bounded tick completed. Inspect durable history before any further advancement. Ticks are not replayable batches.'); }
  }, 'tick');
  for (const [form, idInput, formatInput, kind] of [['report-export-form', 'report-export-id', 'report-export-format', 'reports'], ['run-export-form', 'report-run-id', 'run-export-format', 'runs']]) {
    submit(form, 'export', async current => {
      const id = idValue(idInput), format = $(formatInput).value;
      if (!['json', 'csv'].includes(format)) throw new Error('Choose JSON or CSV.');
      const selected = () => current() && has('export') && $(idInput).value.trim() === id && $(formatInput).value === format;
      const response = await api(`/api/finance/${kind}/${id}/export?format=${format}`, { raw: true });
      if (!selected()) return;
      const blob = await response.blob();
      if (!selected()) return;
      await refreshSession();
      if (!selected()) return;
      const url = URL.createObjectURL(blob); urls.add(url);
      const link = node('a'); link.href = url; link.download = `auditproof-${kind === 'reports' ? 'report' : 'run'}-${id}.${format}`;
      try { document.body.append(link); if (selected()) link.click(); }
      finally { link.remove(); URL.revokeObjectURL(url); urls.delete(url); }
      if (selected()) status('Historical evidence downloaded. Verify JSON offline with independently pinned public trust. CSV is a derived view, not proof.');
    }, 'download');
  }
  $('report-status-refresh').addEventListener('click', () => {
    $('reports-ledger-status').textContent = 'Publication status unavailable until refreshed.';
    $('reports-ledger-status').dataset.tone = '';
    return work(null, async current => {
    $('reports-ledger-status').textContent = 'Checking publication status…';
    try {
      const value = await api('/api/status');
      if (!current()) return;
      const result = integrityState(value);
      $('reports-ledger-status').textContent = `${result.label}. ${result.summary} Checked at ${new Date().toISOString()}. Server-checked ledger commitment does not independently verify this report, business approval or source truth.`;
      $('reports-ledger-status').dataset.tone = result.tone;
      status('Ledger publication status refreshed.');
    } catch (error) {
      if (current()) { $('reports-ledger-status').textContent = 'Publication status unavailable. ' + error.message; $('reports-ledger-status').dataset.tone = 'danger'; }
      throw error;
    }
  }); });
  for (const id of forms) $(id).addEventListener('input', () => {
    if (id === 'schedule-form') { selection++; commands.delete('schedule'); }
    if (id === 'report-create-form') { selection++; commands.delete('report'); }
    if (['schedule-load-form', 'capture-load-form', 'report-load-form'].includes(id)) { invalidate(); $('reports-history').replaceChildren(); }
    if (['report-export-form', 'run-export-form'].includes(id)) selection++;
    controls();
  });
  $('report-mode').addEventListener('change', controls);
  controls();
  return { sessionChanged, clear, suspend };
}
