export function shortHash(value, length = 13) {
  if (!value) return 'No commitment';
  const text = String(value);
  return text.length > length * 2 ? `${text.slice(0, length)}…${text.slice(-8)}` : text;
}

export function eventMatches(event, query) {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return true;
  return [event.id, event.actor, event.action, event.resource, event.sequence]
    .some(value => String(value ?? '').toLocaleLowerCase().includes(needle));
}

export function parseEventData(value) {
  const parsed = JSON.parse(value);
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('Event data must be a JSON object.');
  }
  // Preserve number lexemes and duplicate keys for the server's strict validator.
  return value;
}

export function integrityState(status) {
  if (!status) return { label: 'Not checked', tone: 'neutral', summary: 'Connect to inspect your ledger.' };
  if (status.unavailable) return { label: 'Verification unavailable', tone: 'warning', summary: status.error_message || 'The server could not complete verification. No current integrity result is available.' };
  if (status.verification?.valid === false || status.checkpoint_status === 'invalid') {
    return { label: 'Verification failed', tone: 'danger', summary: status.verification?.error_message || 'The ledger does not match the trusted commitment.' };
  }
  if (status.checkpoint_status === 'retained' && status.verification?.valid === true) {
    return { label: 'Retention verified', tone: 'good', summary: 'The signed commitment matches verified retained storage. Newer entries may be pending publication. Independent custody is not verified.' };
  }
  if (status.checkpoint_status === 'verified' && status.verification?.valid === true) {
    return { label: 'Checkpoint verified', tone: 'good', summary: 'The committed history matches the trusted signed checkpoint. Newer entries may be unanchored.' };
  }
  if (status.checkpoint_status === 'stale') {
    return { label: 'Checkpoint stale', tone: 'warning', summary: 'A checkpoint exists, but it does not meet the freshness policy.' };
  }
  return { label: 'Awaiting checkpoint', tone: 'warning', summary: 'Chain consistency alone does not establish previously committed history. Publish a trusted checkpoint.' };
}

export function readableError(body, fallback) {
  return [body?.detail, body?.title, body?.error?.message, body?.error, body?.message]
    .find(value => typeof value === 'string' && value.trim()) || fallback;
}
