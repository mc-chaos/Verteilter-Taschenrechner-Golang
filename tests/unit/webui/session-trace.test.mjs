// TASK-34.11 AC#3 — login gate, session info, per-user and admin history,
// trace-id adoption and propagation (AB2.2/AB2.3/AB2.4).
// The pinned init()/DOM contract and the trace header contract live in
// ./contract.mjs. Header contract for TASK-34.12: response header
// 'X-Trace-Id' is the primary carrier, W3C 'traceparent' the fallback;
// requests carry the adopted id in 'X-Trace-Id'.
import test from 'node:test';
import assert from 'node:assert/strict';

import * as app from '../../../webui/app.js';
import {
  TRACE_HEADER, HEX32, makeStorage, makeDocument, makeFetch, makeResponse,
  makeSleep, fire, settle,
} from './contract.mjs';

const USER = { sub: 'user-1', name: 'Ada Lovelace', role: 'user' };
const ADMIN = { sub: 'admin-1', name: 'Grace Hopper', role: 'admin' };
const ROWS = [
  { calculation_id: 'c1', operator: '*', left: '7', right: '8', result: '56', created_at: '2026-12-28T12:00:00Z' },
  { calculation_id: 'c2', operator: '-', left: '2', right: '9', result: '-7', created_at: '2026-12-28T11:00:00Z' },
];
const ADMIN_ROWS = [
  { calculation_id: 'c1', operator: '*', left: '7', right: '8', result: '56', created_at: '2026-12-28T12:00:00Z', owner_sub: 'user-1', owner_name: 'Ada Lovelace' },
  { calculation_id: 'c3', operator: '+', left: '3', right: '4', result: '7', created_at: '2026-12-28T10:00:00Z', owner_sub: 'user-2', owner_name: 'Alan Turing' },
];

// opts: { session: response|'throw', sessionHeaders, identity, rows,
//         adminRows, rootTraceId, storage, post, polls }
function makeEnv(opts = {}) {
  const document = makeDocument();
  if (opts.rootTraceId) {
    document.elements.app.setAttribute('data-trace-id', opts.rootTraceId);
  }
  const identity = opts.identity ?? USER;
  const rows = opts.rows ?? ROWS;
  const adminRows = opts.adminRows ?? ADMIN_ROWS;
  let pollIndex = 0;
  const fetch = makeFetch((method, url) => {
    if (url === '/api/session') {
      if (opts.session === 'throw') throw new Error('network down');
      return opts.session ?? makeResponse(200, identity, opts.sessionHeaders ?? {});
    }
    if (url === '/api/history') return makeResponse(200, rows);
    if (url === '/api/admin/history') return makeResponse(200, adminRows);
    if (method === 'POST' && url === '/api/calculate') {
      return opts.post ?? makeResponse(202, { calculation_id: 'c-new' });
    }
    if (url.startsWith('/api/results/')) {
      const polls = opts.polls ?? [() => makeResponse(200, { calculation_id: 'c-new', status: 'done', result: '-3' })];
      const factory = polls[Math.min(pollIndex, polls.length - 1)];
      pollIndex += 1;
      return factory();
    }
    throw new Error(`unexpected request: ${method} ${url}`);
  });
  return { document, fetch, storage: opts.storage ?? makeStorage(), sleep: makeSleep() };
}

function rowTexts(listEl) {
  const rows = listEl.children;
  return rows.map((row) => row.textContent);
}

test('AC3: session 401 shows the login gate and hides the calculator', async () => {
  const env = makeEnv({ session: makeResponse(401, { detail: 'no session', code: 'UNAUTHORIZED' }) });
  await app.init(env);
  await settle();
  const el = env.document.elements;
  assert.equal(el['login-gate'].hidden, false, 'gate must be visible without a session');
  assert.equal(el.calculator.hidden, true, 'calculator must be hidden without a session');
  assert.equal(el['login-link'].href, '/auth/login');
  assert.equal(el.status.textContent, '', '401 is a normal state, not an error message');
  assert.deepEqual(env.fetch.calls.map((c) => c.url), ['/api/session']);
});

test('AC3: a network error on /api/session also shows the gate, not a crash', async () => {
  const env = makeEnv({ session: 'throw' });
  await app.init(env);
  await settle();
  const el = env.document.elements;
  assert.equal(el['login-gate'].hidden, false);
  assert.equal(el.calculator.hidden, true);
  assert.equal(el['login-link'].href, '/auth/login');
});

test('AC3: session 200 shows the calculator, name, localized role and logout', async () => {
  const env = makeEnv();
  await app.init(env);
  await settle();
  const el = env.document.elements;
  assert.equal(el['login-gate'].hidden, true);
  assert.equal(el.calculator.hidden, false);
  assert.equal(el['session-name'].textContent, USER.name);
  assert.equal(el['session-role'].textContent, app.translations.en.roleUser);
  assert.equal(el['logout-link'].href, '/auth/logout');
  assert.equal(el['logout-link'].textContent, app.translations.en.signOut);
});

test('AC3: a user loads /api/history newest first and never the admin endpoint', async function () {
  const env = makeEnv();
  await app.init(env);
  await settle();
  const el = env.document.elements;
  assert.deepEqual(rowTexts(el['history-list']), ['7 * 8 = 56', '2 - 9 = -7']);
  assert.equal(el.history.hidden, false);
  assert.equal(el['admin-history'].hidden, true);
  const urls = env.fetch.calls.map((c) => c.url);
  assert.ok(urls.includes('/api/history'));
  assert.ok(!urls.includes('/api/admin/history'), 'non-admin must not request admin history');
});

test('AC3: an admin additionally loads /api/admin/history with owner display', async function () {
  const env = makeEnv({ identity: ADMIN });
  await app.init(env);
  await settle();
  const el = env.document.elements;
  const urls = env.fetch.calls.map((c) => c.url);
  assert.ok(urls.includes('/api/history'), 'admin also loads the own history');
  assert.ok(urls.includes('/api/admin/history'));
  assert.equal(el['admin-history'].hidden, false);
  assert.deepEqual(rowTexts(el['admin-history-list']), [
    'Ada Lovelace: 7 * 8 = 56',
    'Alan Turing: 3 + 4 = 7',
  ]);
  assert.equal(el['session-role'].textContent, app.translations.en.roleAdmin);
});

test('AC3: an empty history renders the localized empty hint', async function () {
  const env = makeEnv({ rows: [] });
  await app.init(env);
  await settle();
  assert.deepEqual(rowTexts(env.document.elements['history-list']), [app.translations.en.historyEmpty]);
});

test('AC3: session info and history hints are German when German is stored', async function () {
  const env = makeEnv({ rows: [], storage: makeStorage({ 'webui-language': 'de' }) });
  await app.init(env);
  await settle();
  const el = env.document.elements;
  assert.equal(el['session-role'].textContent, app.translations.de.roleUser);
  assert.equal(el['logout-link'].textContent, app.translations.de.signOut);
  assert.deepEqual(rowTexts(el['history-list']), [app.translations.de.historyEmpty]);
});

test('AC3: a 401 during calculation brings the gate back', async () => {
  const env = makeEnv({ post: makeResponse(401, { detail: 'expired', code: 'UNAUTHORIZED' }) });
  await app.init(env);
  await settle();
  const el = env.document.elements;
  el['operand-left'].value = '1';
  el['operand-right'].value = '2';
  el.operator.value = '+';
  fire(el['calc-form'], 'submit');
  await settle();
  assert.equal(el['login-gate'].hidden, false);
  assert.equal(el.calculator.hidden, true);
});

// -- Trace adoption (AB2.2 / AB2.3) ------------------------------------------

test('AC3: data-trace-id on the root is sent with EVERY API request', async () => {
  const rootTrace = 'a'.repeat(32);
  const env = makeEnv({ rootTraceId: rootTrace });
  const handle = await app.init(env);
  await settle();
  const el = env.document.elements;
  el['operand-left'].value = '-7';
  el['operand-right'].value = '2';
  el.operator.value = '/';
  fire(el['calc-form'], 'submit');
  await settle();
  assert.equal(handle.traceId, rootTrace);
  const urls = env.fetch.calls.map((c) => c.url);
  for (const expected of ['/api/session', '/api/history', '/api/calculate', '/api/results/c-new']) {
    assert.ok(urls.includes(expected), `expected request ${expected}`);
  }
  for (const call of env.fetch.calls) {
    assert.equal(call.headers[TRACE_HEADER], rootTrace, `${call.url} must carry the root trace id`);
  }
});

test('AC3: without root attribute the id is adopted from the X-Trace-Id response header', async () => {
  const adopted = 'b'.repeat(32);
  const env = makeEnv({ sessionHeaders: { 'X-Trace-Id': adopted } });
  const handle = await app.init(env);
  await settle();
  assert.equal(handle.traceId, adopted);
  const afterSession = env.fetch.calls.filter((c) => c.url !== '/api/session');
  assert.ok(afterSession.length > 0);
  for (const call of afterSession) {
    assert.equal(call.headers[TRACE_HEADER], adopted, `${call.url} must carry the adopted trace id`);
  }
});

test('AC3: traceparent is the fallback carrier when X-Trace-Id is absent', async () => {
  const traceId = 'c'.repeat(32);
  const env = makeEnv({ sessionHeaders: { traceparent: `00-${traceId}-${'d'.repeat(16)}-01` } });
  const handle = await app.init(env);
  await settle();
  assert.equal(handle.traceId, traceId);
  const afterSession = env.fetch.calls.filter((c) => c.url !== '/api/session');
  for (const call of afterSession) {
    assert.equal(call.headers[TRACE_HEADER], traceId);
  }
});

test('AC3: without any carrier a fresh 32-hex id is generated and used consistently', async () => {
  const env = makeEnv();
  const handle = await app.init(env);
  await settle();
  assert.match(handle.traceId, HEX32);
  const afterSession = env.fetch.calls.filter((c) => c.url !== '/api/session');
  assert.ok(afterSession.length > 0);
  for (const call of afterSession) {
    assert.equal(call.headers[TRACE_HEADER], handle.traceId);
  }
});

test('AC3/AB2.4: a new init (new tab/session) starts a new trace id, never the old one', async () => {
  const first = makeEnv();
  const handleOne = await app.init(first);
  await settle();
  const second = makeEnv();
  const handleTwo = await app.init(second);
  await settle();
  assert.match(handleOne.traceId, HEX32);
  assert.match(handleTwo.traceId, HEX32);
  assert.notEqual(handleTwo.traceId, handleOne.traceId, 'a new transaction needs a new trace id');
  for (const call of second.fetch.calls) {
    assert.notEqual(call.headers[TRACE_HEADER], handleOne.traceId, 'no request may carry the old id');
  }
});

test('AC3: newTraceId yields unique 32-hex lowercase ids', () => {
  const seen = new Set();
  for (let i = 0; i < 100; i += 1) {
    const id = app.newTraceId();
    assert.match(id, HEX32);
    assert.ok(!seen.has(id), 'trace ids must be unique');
    seen.add(id);
  }
});

test('AC3: traceIdFromTraceparent parses valid values and rejects malformed ones', () => {
  const traceId = 'e'.repeat(32);
  assert.equal(app.traceIdFromTraceparent(`00-${traceId}-${'f'.repeat(16)}-01`), traceId);
  assert.equal(app.traceIdFromTraceparent('not-a-traceparent'), null);
  assert.equal(app.traceIdFromTraceparent(`00-${'0'.repeat(32)}-${'f'.repeat(16)}-01`), null);
  assert.equal(app.traceIdFromTraceparent(`00-${traceId}-short-01`), null);
  assert.equal(app.traceIdFromTraceparent(''), null);
});

test('AC3: toggling the language re-renders an existing status message', async () => {
  const env = makeEnv();
  await app.init(env);
  await settle();
  const el = env.document.elements;
  el['operand-left'].value = '-7';
  el['operand-right'].value = '2';
  el.operator.value = '/';
  fire(el['calc-form'], 'submit');
  await settle();
  assert.equal(el.status.textContent, `${app.translations.en.result}: -3`);
  fire(el['lang-toggle'], 'click');
  await settle();
  assert.equal(el.status.textContent, `${app.translations.de.result}: -3`);
});
