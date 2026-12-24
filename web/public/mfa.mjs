// WebAuthn transport only; the server verifies every ceremony and policy binding.
export function decodeBase64URL(value) {
  const binary = atob(value.replace(/-/g, '+').replace(/_/g, '/'));
  return Uint8Array.from(binary, character => character.charCodeAt(0));
}

export function encodeBase64URL(value) {
  const bytes = ArrayBuffer.isView(value) ? new Uint8Array(value.buffer, value.byteOffset, value.byteLength) : new Uint8Array(value);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function publicKeyOptions(options, enrolling = false) {
  if (!options?.publicKey) throw new Error('The sign-in request is invalid. Try connecting again.');
  const source = options.publicKey;
  const result = { ...source, challenge: decodeBase64URL(source.challenge) };
  const key = enrolling ? 'excludeCredentials' : 'allowCredentials';
  if (source[key]) result[key] = source[key].map(credential => ({ ...credential, id: decodeBase64URL(credential.id) }));
  if (enrolling) {
    result.user = { ...source.user, id: decodeBase64URL(source.user.id) };
    if (source.authenticatorSelection?.userVerification !== 'required') throw new Error('User verification is required. Ask your operator to check sign-in settings.');
  } else if (source.userVerification !== 'required') {
    throw new Error('User verification is required. Ask your operator to check sign-in settings.');
  }
  return result;
}

export function credentialJSON(credential) {
  if (!credential) throw new Error('Passkey verification was canceled. Connect again to retry.');
  if (typeof credential.toJSON === 'function') return credential.toJSON();
  const response = {};
  for (const key of ['clientDataJSON', 'attestationObject', 'authenticatorData', 'signature', 'userHandle']) {
    if (credential.response[key] != null) response[key] = encodeBase64URL(credential.response[key]);
  }
  if (typeof credential.response.getTransports === 'function') response.transports = credential.response.getTransports();
  return {
    id: credential.id, rawId: encodeBase64URL(credential.rawId), type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment ?? null,
    response, clientExtensionResults: credential.getClientExtensionResults?.() ?? {},
  };
}

export function mfaError(error) {
  if (error.name === 'NotAllowedError' || error.name === 'AbortError') return 'Passkey verification was canceled or expired. Connect again to retry.';
  if (error.name === 'NotSupportedError' || error.name === 'SecurityError') return 'Passkeys are unavailable here. Use a supported browser at the address supplied by your operator.';
  return error.message;
}

export async function connectWithMFA({ api, token, enrollmentTicket = '', credentials = globalThis.navigator?.credentials, onPrompt = () => {} }) {
  async function finish(start, enrolling) {
    if (!credentials || typeof credentials[enrolling ? 'create' : 'get'] !== 'function') throw new Error('This browser does not support passkeys. Use a supported browser to connect.');
    if (!start.ceremony_id || !start.csrf_token) throw new Error('The sign-in request expired. Connect again to retry.');
    const publicKey = publicKeyOptions(start.options, enrolling);
    onPrompt(enrolling);
    const credential = await credentials[enrolling ? 'create' : 'get']({ publicKey });
    return api('/api/session/mfa/' + (enrolling ? 'enroll/finish' : 'finish'), {
      method: 'POST', headers: { 'X-CSRF-Token': start.csrf_token },
      body: JSON.stringify({ ceremony_id: start.ceremony_id, csrf_token: start.csrf_token, credential: credentialJSON(credential) }),
    });
  }
  if (enrollmentTicket) {
    const start = await api('/api/session/mfa/enroll', { method: 'POST', body: JSON.stringify({ token, enrollment_ticket: enrollmentTicket }) });
    const result = await finish(start, true);
    if (result?.enrolled !== true) throw new Error('Enrollment could not be confirmed. Ask your operator for help.');
  }
  const start = await api('/api/session', { method: 'POST', body: JSON.stringify({ token }) });
  if (start?.mfa_required === true) await finish(start, false);
  else if (!start?.tenant_id) throw new Error('Sign-in could not be confirmed. Connect again to retry.');
  // Read current authority only after the complete login has succeeded.
  const session = await api('/api/session');
  if (!session?.tenant_id || !session?.csrf_token || session.mfa_required) throw new Error('Sign-in could not be confirmed. Connect again to retry.');
  return session;
}
