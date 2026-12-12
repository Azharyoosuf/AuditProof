// Money remains a decimal string from the API through rendering.
export function formatPaise(value) {
  if (typeof value !== 'string' || !/^-?\d+$/.test(value)) return '—';
  const negative = value.startsWith('-');
  const digits = (negative ? value.slice(1) : value).replace(/^0+(?=\d)/, '').padStart(3, '0');
  return (negative ? '-' : '') + digits.slice(0, -2) + '.' + digits.slice(-2) + ' INR';
}

export function identityKey(session) {
  return session ? JSON.stringify([session.tenant_id, session.principal_id || '', session.kind || '', session.role || '']) : '';
}

export function validID(value) {
  return typeof value === 'string' && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(value) && value !== '00000000-0000-0000-0000-000000000000';
}

export function canFinalize(stage, now = Date.now()) {
  return Boolean(stage?.preview?.valid && !stage.finalized && /^[a-f0-9]{64}$/.test(stage.manifest_sha256 || '') && Number.isFinite(Date.parse(stage.expires_at)) && Date.parse(stage.expires_at) > now);
}

// Retain the exact request after transport/server ambiguity; changing inputs starts a new command.
export function commandFor(previous, key, payload, newID = () => crypto.randomUUID()) {
  if (previous?.key === key) return previous;
  return { key, payload, requestID: newID() };
}

export function boundedRows(rows, limit = 100) {
  const all = Array.isArray(rows) ? rows : [];
  return { rows: all.slice(0, limit), shown: Math.min(all.length, limit), total: all.length };
}
