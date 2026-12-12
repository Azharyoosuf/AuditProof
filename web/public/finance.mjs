import { boundedRows, canFinalize, commandFor, formatPaise, identityKey, validID } from '/finance-helpers.mjs';

export function createFinanceConsole({ api, getSession, refreshSession }) {
  const $ = id => document.getElementById(id);
  const node = (tag, text, className) => {
    const el = document.createElement(tag);
    if (text !== undefined) el.textContent = String(text ?? '—');
    if (className) el.className = className;
    return el;
  };
  let sessionKey = '', generation = 0, stageVersion = 0, runVersion = 0;
  let stage = null, runState = null, expiryTimer;
  let pending = false, suspended = false;
  const accepted = new Map();
  const commands = new Map();
  const has = scope => !suspended && Boolean(getSession()?.scopes?.includes('finance:' + scope));
  const status = (area, message, error = false) => {
    $(area + '-status').textContent = message;
    $(area + '-status').dataset.tone = error ? 'danger' : '';
  };
  const detail = (container, entries) => {
    const dl = node('dl', undefined, 'detail-list');
    for (const [label, value] of entries) {
      const row = node('div'); row.append(node('dt', label), node('dd', value)); dl.append(row);
    }
    container.append(dl);
  };
  function table(container, title, rows, columns, total = rows?.length || 0) {
    container.append(node('h3', title));
    const slice = boundedRows(rows);
    container.append(node('p', `${slice.shown} shown / ${total} total${slice.shown < total ? ' · truncated to the first 100 rows' : ''}`, 'panel-note'));
    const wrap = node('div', undefined, 'table-scroll'); wrap.tabIndex = 0;
    wrap.setAttribute('role', 'region'); wrap.setAttribute('aria-label', title);
    const t = node('table'), head = node('thead'), hr = node('tr'), body = node('tbody');
    for (const [label] of columns) { const th = node('th', label); th.scope = 'col'; hr.append(th); }
    head.append(hr);
    for (const row of slice.rows) {
      const tr = node('tr');
      for (const [, value] of columns) tr.append(node('td', value(row)));
      body.append(tr);
    }
    if (!slice.shown) { const tr = node('tr'), td = node('td', 'No rows.'); td.colSpan = columns.length; tr.append(td); body.append(tr); }
    t.append(head, body); wrap.append(t); container.append(wrap);
  }
  function controls() {
    $('import-form').hidden = !has('import');
    $('stage-load-form').hidden = !has('import');
    $('run-create-form').hidden = !has('run');
    $('run-load-form').hidden = !has('view');
    $('finalize-form').hidden = !has('import') || Boolean(stage?.finalized);
    $('stage-submit').disabled = pending || !has('import');
    $('stage-load').disabled = pending || !has('import');
    $('finalize-submit').disabled = pending || !has('import') || !canFinalize(stage) || !$('digest-confirm').checked;
    $('digest-confirm').disabled = pending || !has('import') || !canFinalize(stage);
    $('run-create').disabled = pending || !has('run');
    $('run-load').disabled = pending || !has('view');
    const actionable = Boolean(runState && !pending);
    $('review-panels').hidden = !runState;
    $('review-form').hidden = !has('propose') && !has('review');
    $('approval-form').hidden = !has('approve');
    for (const option of $('review-kind').options) {
      option.disabled = option.value === 'disposition' ? !has('review') : !has('propose');
    }
    if ($('review-kind').selectedOptions[0]?.disabled) $('review-kind').value = has('propose') ? 'proposal' : 'disposition';
    const disposition = $('review-kind').value === 'disposition';
    $('proposal-id').disabled = pending || !disposition;
    $('review-decision').disabled = pending || !disposition;
    $('review-target').disabled = pending || disposition;
    $('review-submit').disabled = !actionable || !(disposition ? has('review') : has('propose'));
    $('approval-submit').disabled = !actionable || Boolean(runState?.approved) || !has('approve') || !$('approval-confirm').checked;
    for (const id of ['import-form', 'stage-load-form', 'finalize-form', 'run-create-form', 'run-load-form', 'review-form', 'approval-form']) {
      $(id).setAttribute('aria-busy', String(pending));
      // Freeze command inputs so a response cannot be confused with changed form values.
      for (const input of $(id).querySelectorAll('input, textarea, select')) {
        if (!['digest-confirm', 'proposal-id', 'review-decision', 'review-target'].includes(input.id)) input.disabled = pending;
      }
    }
  }
  function clearStage() {
    stageVersion++; stage = null; clearTimeout(expiryTimer);
    $('digest-confirm').checked = false; $('import-preview').replaceChildren(); $('stage-panel').hidden = true;
    commands.delete('finalize'); controls();
  }
  function clearRun() {
    runVersion++; runState = null;
    $('run-result').replaceChildren(); $('run-panel').hidden = true; $('review-panels').hidden = true;
    $('review-form').reset(); $('approval-form').reset();
    $('review-target').replaceChildren(); $('proposal-id').replaceChildren();
    commands.delete('review'); commands.delete('approval'); controls();
  }
  function clear() {
    generation++; stageVersion++; runVersion++; pending = false; suspended = false;
    commands.clear(); accepted.clear(); clearStage(); clearRun();
    for (const id of ['import-form', 'stage-load-form', 'run-create-form', 'run-load-form', 'review-form', 'approval-form']) $(id).reset();
    $('accepted-sources').replaceChildren(); status('import', ''); status('run', '');
    controls();
  }
  function sessionChanged(session) {
    const key = identityKey(session);
    if (sessionKey !== key) { sessionKey = key; clear(); }
    suspended = false;
    if (!has('import')) clearStage();
    if (!has('view')) clearRun();
    controls();
  }
  function suspend(message = 'Session permissions are unavailable.') {
    // Keep frozen commands for an exact retry after a same-identity permission refresh.
    // Identity changes and logout still clear all state through sessionChanged/clear.
    suspended = true; generation++; pending = false; controls();
    const explanation = message + ' Actions are disabled. Refresh status to recheck permissions; unchanged retries retain their request ID.';
    status('import', explanation, true);
    status('run', explanation, true);
  }
  function remember(result, kind) {
    if (!validID(result?.id)) return;
    accepted.set(result.id, kind);
    $('accepted-sources').replaceChildren();
    for (const [id, type] of accepted) $('accepted-sources').append(node('p', `${type}: ${id}`, 'mono'));
    $(kind === 'invoice' ? 'invoice-source-id' : 'payment-source-id').value = result.id;
  }
  function renderStage(value) {
    stage = value; $('stage-id').value = value.id; $('digest-confirm').checked = false;
    $('stage-panel').hidden = false;
    const box = $('import-preview'); box.replaceChildren();
    const p = value.preview;
    detail(box, [['Stage ID', value.id], ['Source kind', value.source_type], ['Filename', value.filename], ['Rows / duplicates / errors', `${p.row_count} / ${p.duplicate_count} / ${p.error_count}`], ['Total (valid rows)', formatPaise(p.total_paise)], ['Original SHA256', value.original_sha256], ['Manifest SHA256', value.manifest_sha256 || 'Unavailable · cannot accept'], ['Expires at', value.expires_at], ['Preview state', value.finalized ? 'Already accepted' : !p.valid ? 'Invalid · cannot accept' : canFinalize(value) ? 'Valid · awaiting explicit confirmation' : 'Expired or missing digest · cannot accept']]);
    table(box, 'Preview rows', p.rows, [['Ordinal', r => r.ordinal], ['Invoice ID', r => r.invoice_id], ['Payment ID', r => r.payment_id], ['Party', r => r.party_id], ['Date', r => r.date], ['Original decimal', r => r.original_amount], ['Amount', r => `${formatPaise(r.amount_paise)} (${r.amount_paise} paise)`]], p.rows?.length || 0);
    table(box, 'Validation errors', p.errors, [['CSV line', r => r.row], ['Field', r => r.field], ['Error', r => r.code]], p.error_count);
    $('digest-confirm-label').textContent = `I inspected this preview and confirm manifest SHA256 ${value.manifest_sha256 || '(missing)'}. Accept this source permanently.`;
    if (value.finalized) { remember(value.finalized, value.source_type); box.append(node('p', `Accepted source ID: ${value.finalized.id}. Committed; publication not checked.`)); }
    clearTimeout(expiryTimer);
    const remaining = Date.parse(value.expires_at) - Date.now();
    if (remaining > 0 && remaining < 2147483647) expiryTimer = setTimeout(() => { $('digest-confirm').checked = false; controls(); status('import', 'The stage has expired. Stage the CSV again before accepting.', true); }, remaining + 1);
    controls();
  }
  function renderRun(value) {
    runState = value; $('run-id').value = value.run.id; $('run-panel').hidden = false;
    const box = $('run-result'); box.replaceChildren();
    const r = value.run, s = value.summary;
    detail(box, [['Run ID', r.id], ['Created by', r.principal_id], ['Invoice source', r.invoice_source_id], ['Payment source', r.payment_source_id], ['Invoice dates [from, to)', `${r.invoice_from} → ${r.invoice_to}`], ['Payment cutoff (exclusive)', r.payments_before], ['Manifest SHA256', value.manifest_sha256], ['Review head SHA256', value.review_head_sha256 || '(empty · no reviews)'], ['Exceptions / unresolved', `${value.exception_count} / ${value.unresolved_count}`], ['Approval', value.approved ? `Approved by ${value.approval?.principal_id || 'server-validated approver'} · publication not checked` : 'Not approved'], ['Due', formatPaise(s.due_paise)], ['Applied', formatPaise(s.applied_paise)], ['Variance', formatPaise(s.variance_paise)], ['Positive variance', formatPaise(s.positive_variance_paise)], ['Overpayment', formatPaise(s.overpayment_paise)]]);
    const buckets = [];
    for (const [kind, map] of [['invoice', s.invoice_buckets], ['payment', s.payment_buckets]]) for (const [name, bucket] of Object.entries(map || {})) buckets.push({ kind, name, ...bucket });
    table(box, 'Summary classifications · raw source amounts', buckets, [['Source', x => x.kind], ['Status', x => x.name], ['Count', x => x.count], ['Raw amount', x => formatPaise(x.raw_paise)]]);
    table(box, 'Results and flags', r.rows, [['Source', x => x.source_type], ['Ordinal', x => x.ordinal], ['Status', x => x.status], ['Due', x => formatPaise(x.due_paise)], ['Applied', x => formatPaise(x.applied_paise)], ['Variance', x => formatPaise(x.variance_paise)], ['Flags', x => (x.flags || []).join(', ') || '—']]);
    table(box, 'Required review targets', value.review_targets, [['Source', x => x.source_type], ['Ordinal', x => x.ordinal]]);
    table(box, 'Review history (append order)', value.reviews, [['ID', x => x.id], ['Kind', x => x.kind], ['Principal', x => x.principal_id], ['Target', x => `${x.source_type || 'run'} ${x.ordinal || ''}`], ['Proposal', x => x.proposal_id || '—'], ['Decision', x => x.decision || '—'], ['Reason', x => x.reason]]);
    if (value.approval) detail(box, [['Approval ID', value.approval.id], ['Approval reason', value.approval.reason], ['Approved review head', value.approval.review_head_sha256 || '(empty)']]);
    const target = $('review-target'); target.replaceChildren(new Option('Run-level note', ''));
    for (const t of (value.review_targets || [])) target.append(new Option(`${t.source_type} row ${t.ordinal}`, `${t.source_type}:${t.ordinal}`));
    const proposals = $('proposal-id'); proposals.replaceChildren(new Option('Select a proposal', ''));
    for (const p of (value.reviews || []).filter(x => x.kind === 'proposal')) proposals.append(new Option(`${p.id} · ${p.source_type || 'run'} ${p.ordinal || ''} · ${p.principal_id}`, p.id));
    $('approval-confirm').checked = false; controls();
  }
  function requireID(value) { if (!validID(value)) throw new Error('Enter a valid lowercase UUID.'); return value; }
  async function fresh(scope, token) {
    await refreshSession();
    if (token !== generation || !has(scope)) throw new Error('Session or permission changed. Refresh and load the state again.');
  }
  function command(name, key, payload) {
    const c = commandFor(commands.get(name), key, payload); commands.set(name, c); return c;
  }
  async function send(name, path, c) {
    const token = generation;
    const current = () => token === generation && commands.get(name) === c;
    const body = c.payload instanceof FormData ? c.payload : JSON.stringify({ ...c.payload, request_id: c.requestID });
    try {
      const result = await api(path, { method: 'POST', body });
      if (current()) commands.delete(name);
      return result;
    } catch (error) {
      if (current()) {
        if (error.status && error.status < 500) commands.delete(name);
        if (error.status === 403) suspend();
      }
      throw error;
    }
  }
  async function work(area, action) {
    if (pending) return;
    const token = generation; pending = true; status(area, 'Working…'); controls();
    try { await action(token); }
    catch (error) {
      if (token === generation) status(area, error.message + (!error.status || error.status >= 500 ? ' The outcome may be unknown. Retry unchanged inputs to reuse the same request ID.' : ''), true);
    } finally { if (token === generation) { pending = false; controls(); } }
  }
  async function loadRun(id, token, version) {
    try {
      const value = await api('/api/finance/runs/' + encodeURIComponent(id));
      if (token !== generation || version !== runVersion) return;
      renderRun(value); status('run', 'Run loaded. Financial claims and publication are separate checks.');
    } catch (error) {
      if (token === generation && version === runVersion) { clearRun(); throw error; }
    }
  }
  $('import-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('import', async token => {
      await fresh('import', token);
      const file = $('import-file').files[0], kind = $('import-kind').value;
      if (!file || file.size > 1048576) throw new Error('Choose a CSV file no larger than 1 MiB.');
      const key = JSON.stringify([kind, file.name, file.size, file.lastModified]);
      let c = commands.get('stage');
      if (!c || c.key !== key || c.file !== file) {
        c = command('stage', key, new FormData()); c.file = file;
        c.payload.append('source_type', kind); c.payload.append('request_id', c.requestID); c.payload.append('file', file, file.name);
      }
      clearStage(); const version = stageVersion;
      const result = await send('stage', '/api/finance/imports', c);
      if (token !== generation || version !== stageVersion) return;
      renderStage(result); status('import', result.preview.valid ? 'Preview ready. Inspect the exact digest before accepting.' : 'CSV validation failed. Nothing has been accepted.');
    });
  });
  for (const id of ['import-file', 'import-kind']) $(id).addEventListener('change', () => { commands.delete('stage'); clearStage(); status('import', 'Source selection changed. Preview the selected CSV before accepting.'); });
  $('stage-id').addEventListener('input', () => { clearStage(); });
  $('stage-load-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('import', async token => {
      await fresh('import', token); const id = requireID($('stage-id').value.trim());
      clearStage(); const version = stageVersion;
      const value = await api('/api/finance/imports/' + encodeURIComponent(id));
      if (token !== generation || version !== stageVersion) return;
      renderStage(value); status('import', 'Stage loaded. Inspect its preview and digest.');
    });
  });
  $('digest-confirm').addEventListener('change', controls);
  $('finalize-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('import', async token => {
      await fresh('import', token);
      if (!canFinalize(stage) || !$('digest-confirm').checked) throw new Error('A valid unexpired stage and explicit digest confirmation are required.');
      const selected = stage, version = stageVersion;
      const payload = { expected_manifest_sha256: selected.manifest_sha256 };
      const c = command('finalize', JSON.stringify([selected.id, payload]), payload);
      try {
        const result = await send('finalize', '/api/finance/imports/' + selected.id + '/finalize', c);
        if (token !== generation || version !== stageVersion) return;
        selected.finalized = result; renderStage(selected);
        status('import', `${result.replay ? 'Replayed acceptance' : 'Source accepted'}: ${result.id}. Committed; publication not checked.`);
      } catch (error) {
        if (token === generation && error.status && error.status < 500) clearStage();
        throw error;
      }
    });
  });
  $('run-create-form').addEventListener('input', () => commands.delete('create'));
  $('run-create-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('run', async token => {
      await fresh('run', token);
      const payload = Object.fromEntries(['invoice_source_id', 'payment_source_id', 'invoice_from', 'invoice_to', 'payments_before'].map(name => [name, $('run-create-form').elements.namedItem(name).value.trim()]));
      requireID(payload.invoice_source_id); requireID(payload.payment_source_id);
      if (!payload.invoice_from || !payload.invoice_to || !payload.payments_before || payload.invoice_from >= payload.invoice_to) throw new Error('Choose an increasing half-open invoice date range and a payment cutoff.');
      const c = command('create', JSON.stringify(payload), payload);
      clearRun(); const version = runVersion;
      const result = await send('create', '/api/finance/runs', c);
      if (token !== generation || version !== runVersion) return;
      $('run-id').value = result.id;
      status('run', `${result.replay ? 'Replayed' : 'Created'} run ${result.id}. Loading current review state…`);
      await loadRun(result.id, token, version);
    });
  });
  $('run-id').addEventListener('input', clearRun);
  $('run-load-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('run', async token => {
      await fresh('view', token); const id = requireID($('run-id').value.trim());
      clearRun(); await loadRun(id, token, runVersion);
    });
  });
  $('review-kind').addEventListener('change', () => { commands.delete('review'); controls(); });
  $('review-form').addEventListener('input', () => commands.delete('review'));
  $('review-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('run', async token => {
      const kind = $('review-kind').value; await fresh(kind === 'disposition' ? 'review' : 'propose', token);
      if (!runState) throw new Error('Load an actionable run first.');
      const run = runState, version = runVersion;
      let source = '', ordinal = 0, proposal = '';
      if (kind === 'disposition') {
        proposal = $('proposal-id').value; requireID(proposal);
        const p = run.reviews.find(x => x.id === proposal && x.kind === 'proposal');
        if (!p) throw new Error('Choose a proposal from the loaded run.');
        source = p.source_type; ordinal = p.ordinal;
      } else if ($('review-target').value) {
        const parts = $('review-target').value.split(':'); source = parts[0]; ordinal = Number(parts[1]);
      }
      const reason = $('review-reason').value.trim();
      if (!reason) throw new Error('Enter a review reason.');
      const payload = { expected_review_sha256: run.review_head_sha256, kind, proposal_id: proposal, source_type: source, ordinal, decision: kind === 'disposition' ? $('review-decision').value : '', reason };
      const c = command('review', JSON.stringify([run.run.id, payload]), payload);
      try {
        await send('review', '/api/finance/runs/' + run.run.id + '/reviews', c);
        if (token !== generation || version !== runVersion) return;
        $('review-reason').value = ''; await loadRun(run.run.id, token, version);
      } catch (error) {
        if (token === generation && version === runVersion && error.status && error.status < 500) clearRun();
        throw error;
      }
    });
  });
  $('approval-confirm').addEventListener('change', controls);
  $('approval-form').addEventListener('input', () => commands.delete('approval'));
  $('approval-form').addEventListener('submit', event => {
    event.preventDefault();
    return work('run', async token => {
      await fresh('approve', token);
      if (!runState || runState.approved || !$('approval-confirm').checked) throw new Error('Load a run and explicitly confirm approval. The server checks eligible dispositions.');
      const run = runState, version = runVersion, reason = $('approval-reason').value.trim();
      if (!reason) throw new Error('Enter an approval reason.');
      const payload = { expected_review_sha256: run.review_head_sha256, reason };
      const c = command('approval', JSON.stringify([run.run.id, payload]), payload);
      try {
        await send('approval', '/api/finance/runs/' + run.run.id + '/approvals', c);
        if (token !== generation || version !== runVersion) return;
        $('approval-reason').value = ''; await loadRun(run.run.id, token, version);
      } catch (error) {
        if (token === generation && version === runVersion && error.status && error.status < 500) clearRun();
        throw error;
      }
    });
  });
  controls();
  return { sessionChanged, clear, suspend };
}
