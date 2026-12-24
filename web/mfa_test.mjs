import test from 'node:test';
import assert from 'node:assert/strict';
import { decodeBase64URL, encodeBase64URL, publicKeyOptions, credentialJSON, connectWithMFA, mfaError } from './public/mfa.mjs';
const options = { publicKey: { challenge: 'AAH_', userVerification: 'required', allowCredentials: [{ id: 'AQI', type: 'public-key' }] } };
const start = { mfa_required: true, ceremony_id: 'ceremony', csrf_token: 'preauth', options };
const identity = { tenant_id: 'tenant', csrf_token: 'session' };
const credential = { toJSON: () => ({ id: 'id', type: 'public-key', response: {} }) };

test('WebAuthn options decode without mutation or downgrading verification', () => {
  const result = publicKeyOptions(options);
  assert.deepEqual([...result.challenge], [0, 1, 255]);
  assert.deepEqual([...result.allowCredentials[0].id], [1, 2]);
  assert.equal(options.publicKey.challenge, 'AAH_');
  assert.throws(() => publicKeyOptions({ publicKey: { challenge: 'AA', userVerification: 'preferred' } }), /required/);
  const registration = publicKeyOptions({ publicKey: { challenge: 'AA', user: { id: 'AQ' }, authenticatorSelection: { userVerification: 'required' }, excludeCredentials: [{ id: 'Ag' }] } }, true);
  assert.deepEqual([...registration.user.id], [1]);
  assert.deepEqual([...registration.excludeCredentials[0].id], [2]);
});

test('base64url encoding respects typed array offsets and fallback credential fields', () => {
  assert.equal(encodeBase64URL(new Uint8Array([8, 255, 7]).subarray(1, 2)), '_w');
  assert.deepEqual([...decodeBase64URL('_w')], [255]);
  const result = credentialJSON({ id: 'id', type: 'public-key', rawId: new Uint8Array([1]), response: { clientDataJSON: new Uint8Array([2]), signature: new Uint8Array([3]), userHandle: null }, getClientExtensionResults: () => ({}) });
  assert.equal(result.response.signature, 'Aw');
  assert.equal(result.rawId, 'AQ');
  assert.equal(result.response.userHandle, undefined);
});

test('login completes preauth with its CSRF before reading authority; secrets unchanged', async () => {
  const calls = [];
  const session = await connectWithMFA({ token: ' token ', credentials: { get: async () => credential }, api: async (path, request) => {
    calls.push([path, request]);
    return calls.length === 1 ? start : calls.length === 2 ? identity : identity;
  } });
  assert.equal(session, identity);
  assert.equal(JSON.parse(calls[0][1].body).token, ' token ');
  assert.equal(calls[1][0], '/api/session/mfa/finish');
  assert.equal(calls[1][1].headers['X-CSRF-Token'], 'preauth');
  assert.equal(JSON.parse(calls[1][1].body).csrf_token, 'preauth');
  assert.equal(calls[2][1], undefined);
});

test('enrollment success requires separate login and assertion', async () => {
  const paths = [];
  const enroll = { ...start, options: { publicKey: { challenge: 'AA', user: { id: 'AQ' }, authenticatorSelection: { userVerification: 'required' } } } };
  await connectWithMFA({ token: 't', enrollmentTicket: 'ticket', credentials: { create: async () => credential, get: async () => credential }, api: async path => {
    paths.push(path);
    return [enroll, { enrolled: true }, start, identity, identity][paths.length - 1];
  } });
  assert.deepEqual(paths, ['/api/session/mfa/enroll', '/api/session/mfa/enroll/finish', '/api/session', '/api/session/mfa/finish', '/api/session']);
});

test('canceled and unsupported MFA never reads authenticated authority', async () => {
  for (const credentials of [null, { get: async () => { throw Object.assign(new Error(), { name: 'NotAllowedError' }); } }]) {
    let calls = 0;
    await assert.rejects(connectWithMFA({ token: 't', credentials, api: async () => { calls++; return start; } }));
    assert.equal(calls, 1);
  }
  assert.match(mfaError({ name: 'NotAllowedError' }), /canceled or expired/);
});

test('reference mode retains token exchange followed by identity read', async () => {
  let calls = 0;
  assert.equal(await connectWithMFA({ token: 't', credentials: null, api: async () => { calls++; return identity; } }), identity);
  assert.equal(calls, 2);
});

test('failed finish and unconfirmed enrollment never proceed to session reads', async () => {
  let calls = 0;
  await assert.rejects(connectWithMFA({ token: 't', credentials: { get: async () => credential }, api: async () => {
    if (++calls === 1) return start;
    throw new Error('The request expired.');
  } }), /expired/);
  assert.equal(calls, 2);
  calls = 0;
  await assert.rejects(connectWithMFA({ token: 't', enrollmentTicket: 'ticket', credentials: { create: async () => credential }, api: async () => {
    if (++calls === 1) return { ...start, options: { publicKey: { challenge: 'AA', user: { id: 'AQ' }, authenticatorSelection: { userVerification: 'required' } } } };
    return {};
  } }), /Enrollment could not be confirmed/);
  assert.equal(calls, 2);
});
