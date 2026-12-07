import test from 'node:test';
import assert from 'node:assert/strict';
import { eventMatches, integrityState, parseEventData, readableError, shortHash } from './public/helpers.mjs';

test('missing or stale checkpoints never display a verified state', () => {
  assert.equal(integrityState(null).tone, 'neutral');
  assert.equal(integrityState({ verification: { valid: true }, checkpoint_status: 'missing' }).tone, 'warning');
  assert.equal(integrityState({ verification: { valid: true }, checkpoint_status: 'stale' }).tone, 'warning');
  assert.equal(integrityState({ unavailable: true }).tone, 'warning');
});

test('verification failure overrides an otherwise verified checkpoint label', () => {
  const result = integrityState({ verification: { valid: false, error_message: 'Head mismatch' }, checkpoint_status: 'verified' });
  assert.equal(result.tone, 'danger');
  assert.equal(result.summary, 'Head mismatch');
  assert.equal(integrityState({ verification: { valid: true }, checkpoint_status: 'invalid' }).tone, 'danger');
  assert.equal(integrityState({ verification: { valid: true }, checkpoint_status: 'verified' }).tone, 'good');
});

test('event data accepts only JSON objects', () => {
  const raw = '{"amount":100,"metadata":{"source":"test"}}';
  assert.equal(parseEventData(raw), raw);
  for (const value of ['null', '[]', 'true', '2', '"text"', '{bad}']) assert.throws(() => parseEventData(value));
});

test('event filters inspect selected fields without treating payload as markup', () => {
  const event = { id: 'event-1', actor: 'User:Alex', action: 'invoice.approved', resource: 'invoice:44', sequence: 12, data: { secret: 'needle' } };
  assert.ok(eventMatches(event, ' ALEX '));
  assert.ok(eventMatches(event, '12'));
  assert.ok(eventMatches(event, ''));
  assert.equal(eventMatches(event, 'needle'), false);
});

test('API errors support problem details and ordinary errors', () => {
  assert.equal(readableError({ detail: 'Access denied' }, 'fallback'), 'Access denied');
  assert.equal(readableError({ error: 'Invalid request' }, 'fallback'), 'Invalid request');
  assert.equal(readableError(null, 'fallback'), 'fallback');
  assert.equal(readableError({ type: 'urn:auditproof:error:event_conflict', title: 'event conflict', status: 409 }, 'fallback'), 'event conflict');
  assert.equal(readableError({ detail: {}, title: 17, error: { message: [] }, message: false }, 'fallback'), 'fallback');
});

test('commitment placeholders never imply a hash exists', () => {
  assert.equal(shortHash(''), 'No commitment');
  assert.equal(shortHash('v2:123'), 'v2:123');
  assert.match(shortHash('a'.repeat(64)), /…/);
});


test('retained status reports storage verification without claiming independent custody', () => {
  const result = integrityState({ checkpoint_status: 'retained', verification: { valid: true }, independent_custody_verified: false });
  assert.equal(result.label, 'Retention verified');
  assert.equal(result.tone, 'good');
  assert.match(result.summary, /Independent custody is not verified/);
  assert.equal(integrityState({ checkpoint_status: 'retained', verification: { valid: false } }).tone, 'danger');
});
