// TASK-34.11 AC#2 — calculation submit, 500 ms polling, exact 5 s timeout,
// done/error/overloaded/validation rendering, history stays visible.
// The pinned calculate()/init() contract lives in ./contract.mjs.
// Fake fetch and fake sleep make the timing deterministic: the tests assert
// the requested delays and the exact request order, not wall-clock time.
import test from 'node:test';
import assert from 'node:assert/strict';

import * as app from '../../../webui/app.js';
import {
  TRACE_HEADER, makeStorage, makeDocument, makeFetch, makeResponse,
  makeSleep, fire, settle,
} from './contract.mjs';

const ID = '11111111-2222-3333-4444-555555555555';
const TRACE = 'a'.repeat(32);

// routes: { post: () => response, polls: [() => response, ...] }
// The last poll response repeats once the list is exhausted.
function makeCalcDeps(routes) {
  const events = [];
  const sleep = makeSleep(events);
  let pollIndex = 0;
  const fetch = makeFetch((method, url) => {
    events.push([method, url]);
    if (method === 'POST') return routes.post();
    const factory = routes.polls[Math.min(pollIndex, routes.polls.length - 1)];
    pollIndex += 1;
    return factory();
  });
  return { deps: { fetch, sleep, traceId: TRACE }, events, fetch };
}

const accepted = () => makeResponse(202, { calculation_id: ID });
const pending504 = () => makeResponse(504, { detail: 'no result within the waiting window', code: 'TIMEOUT' });
const done = (result) => makeResponse(200, { calculation_id: ID, status: 'done', result });

test('AC2: POST /api/calculate sends exactly {operator,left,right} as JSON with trace header', async () => {
  const { deps, fetch } = makeCalcDeps({ post: accepted, polls: [() => done('-3')] });
  const outcome = await app.calculate(deps, { operator: '/', left: '-7', right: '2' });
  assert.deepEqual(outcome, { state: 'done', result: '-3', calculation_id: ID });
  const post = fetch.calls[0];
  assert.equal(post.method, 'POST');
  assert.equal(post.url, '/api/calculate');
  assert.equal(post.headers['Content-Type'], 'application/json');
  assert.equal(post.headers[TRACE_HEADER], TRACE);
  assert.deepEqual(JSON.parse(post.body), { operator: '/', left: '-7', right: '2' });
  const poll = fetch.calls[1];
  assert.equal(poll.method, 'GET');
  assert.equal(poll.url, `/api/results/${ID}`);
  assert.equal(poll.headers[TRACE_HEADER], TRACE);
});

test('AC2: polling waits 500 ms before each poll and stops immediately on done', async () => {
  const { deps, events } = makeCalcDeps({
    post: accepted,
    polls: [pending504, () => done('56')],
  });
  const outcome = await app.calculate(deps, { operator: '*', left: '7', right: '8' });
  assert.deepEqual(outcome, { state: 'done', result: '56', calculation_id: ID });
  assert.deepEqual(events, [
    ['POST', '/api/calculate'],
    ['sleep', 500], ['GET', `/api/results/${ID}`],
    ['sleep', 500], ['GET', `/api/results/${ID}`],
  ]);
});

test('AC2: timeout after exactly 5000 ms — 10 polls at 500 ms, nothing afterwards', async () => {
  const { deps, events, fetch } = makeCalcDeps({ post: accepted, polls: [pending504] });
  const outcome = await app.calculate(deps, { operator: '+', left: '1', right: '2' });
  assert.deepEqual(outcome, { state: 'timeout' });
  const sleeps = events.filter((e) => e[0] === 'sleep');
  const gets = events.filter((e) => e[0] === 'GET');
  assert.equal(sleeps.length, 10, 'exactly 10 poll intervals');
  assert.ok(sleeps.every((e) => e[1] === 500), 'every interval is 500 ms');
  assert.equal(sleeps.reduce((sum, e) => sum + e[1], 0), 5000, 'total wait is exactly 5 s');
  assert.equal(gets.length, 10, 'no 11th poll');
  assert.equal(fetch.calls.length, 11, 'POST plus 10 polls, no request after the deadline');
  assert.deepEqual(events.at(-1), ['GET', `/api/results/${ID}`], 'no sleep after the last poll');
  // Order: POST, then strictly alternating sleep/GET.
  assert.deepEqual(events[0], ['POST', '/api/calculate']);
  for (let i = 1; i < events.length; i += 2) {
    assert.deepEqual(events[i], ['sleep', 500]);
    assert.deepEqual(events[i + 1], ['GET', `/api/results/${ID}`]);
  }
});

test('AC2: a 504 TIMEOUT poll is not terminal before the 5 s deadline', async () => {
  const { deps, events } = makeCalcDeps({
    post: accepted,
    polls: [pending504, pending504, () => done('9')],
  });
  const outcome = await app.calculate(deps, { operator: '+', left: '4', right: '5' });
  assert.deepEqual(outcome, { state: 'done', result: '9', calculation_id: ID });
  assert.equal(events.filter((e) => e[0] === 'GET').length, 3);
});

test('AC2: a 200 result with status timeout stops polling at once', async () => {
  const { deps, events } = makeCalcDeps({
    post: accepted,
    polls: [() => makeResponse(200, {
      calculation_id: ID,
      status: 'timeout',
      error: { code: 'TIMEOUT', detail: 'no result within the waiting window' },
    })],
  });
  const outcome = await app.calculate(deps, { operator: '+', left: '1', right: '1' });
  assert.deepEqual(outcome, { state: 'timeout' });
  assert.equal(events.filter((e) => e[0] === 'GET').length, 1);
});

test('AC2: a 200 result with status error yields the error code and detail', async () => {
  const { deps, events } = makeCalcDeps({
    post: accepted,
    polls: [() => makeResponse(200, {
      calculation_id: ID,
      status: 'error',
      error: { code: 'DIVISION_BY_ZERO', detail: 'Operand must not be zero.' },
    })],
  });
  const outcome = await app.calculate(deps, { operator: '/', left: '5', right: '0' });
  assert.equal(outcome.state, 'error');
  assert.equal(outcome.code, 'DIVISION_BY_ZERO');
  assert.equal(outcome.detail, 'Operand must not be zero.');
  assert.equal(events.filter((e) => e[0] === 'GET').length, 1);
});

test('AC2: a 404 NOT_FOUND poll stops polling and yields an error outcome', async () => {
  const { deps, events } = makeCalcDeps({
    post: accepted,
    polls: [() => makeResponse(404, { detail: 'unknown calculation ID', code: 'NOT_FOUND' })],
  });
  const outcome = await app.calculate(deps, { operator: '+', left: '1', right: '1' });
  assert.equal(outcome.state, 'error');
  assert.equal(outcome.code, 'NOT_FOUND');
  assert.equal(events.filter((e) => e[0] === 'GET').length, 1);
});

for (const code of ['INVALID_REQUEST', 'INVALID_OPERAND', 'INVALID_OPERATOR']) {
  test(`AC2: 400 ${code} yields a validation outcome without polling`, async () => {
    const { deps, events } = makeCalcDeps({
      post: () => makeResponse(400, { detail: 'invalid input', code }),
      polls: [() => done('1')],
    });
    const outcome = await app.calculate(deps, { operator: '+', left: '0', right: '1' });
    assert.deepEqual(outcome, { state: 'validation', code });
    assert.deepEqual(events, [['POST', '/api/calculate']], 'no sleep and no poll on validation errors');
  });
}

test('AC2: 503 OVERLOADED yields the overloaded outcome without polling', async () => {
  const { deps, events } = makeCalcDeps({
    post: () => makeResponse(503, { detail: 'Backpressure limit reached.', code: 'OVERLOADED' }),
    polls: [() => done('1')],
  });
  const outcome = await app.calculate(deps, { operator: '+', left: '1', right: '1' });
  assert.deepEqual(outcome, { state: 'overloaded', code: 'OVERLOADED' });
  assert.deepEqual(events, [['POST', '/api/calculate']]);
});

test('AC2: 401 on submit yields unauthenticated without polling', async () => {
  const { deps, events } = makeCalcDeps({
    post: () => makeResponse(401, { detail: 'no session', code: 'UNAUTHORIZED' }),
    polls: [() => done('1')],
  });
  const outcome = await app.calculate(deps, { operator: '+', left: '1', right: '1' });
  assert.deepEqual(outcome, { state: 'unauthenticated' });
  assert.deepEqual(events, [['POST', '/api/calculate']]);
});

test('AC2: an unexpected 500 yields an error outcome with the stable code', async () => {
  const { deps } = makeCalcDeps({
    post: () => makeResponse(500, { detail: 'internal error', code: 'INTERNAL_ERROR' }),
    polls: [() => done('1')],
  });
  const outcome = await app.calculate(deps, { operator: '+', left: '1', right: '1' });
  assert.equal(outcome.state, 'error');
  assert.equal(outcome.code, 'INTERNAL_ERROR');
});

test('AC2: messageForOutcome localizes every state in EN and DE', () => {
  const cases = [
    [{ state: 'done', result: '-3' }, (l) => `${app.t(l, 'result')}: -3`],
    [{ state: 'pending' }, (l) => app.t(l, 'pending')],
    [{ state: 'timeout' }, (l) => app.t(l, 'timeout')],
    [{ state: 'overloaded', code: 'OVERLOADED' }, (l) => app.t(l, 'overloaded')],
    [{ state: 'validation', code: 'INVALID_REQUEST' }, (l) => app.t(l, 'invalidRequest')],
    [{ state: 'validation', code: 'INVALID_OPERAND' }, (l) => app.t(l, 'invalidOperand')],
    [{ state: 'validation', code: 'INVALID_OPERATOR' }, (l) => app.t(l, 'invalidOperator')],
    [{ state: 'validation', code: 'SOMETHING_NEW' }, (l) => app.t(l, 'calculationFailed')],
    [{ state: 'error', code: 'DIVISION_BY_ZERO' }, (l) => app.t(l, 'divisionByZero')],
    [{ state: 'error', code: 'NOT_FOUND' }, (l) => app.t(l, 'notFound')],
    [{ state: 'error', code: 'TIMEOUT' }, (l) => app.t(l, 'timeout')],
    [{ state: 'error', code: 'INTERNAL_ERROR' }, (l) => app.t(l, 'calculationFailed')],
    [{ state: 'unauthenticated' }, (l) => app.t(l, 'signIn')],
  ];
  for (const [outcome, expected] of cases) {
    for (const lang of ['en', 'de']) {
      assert.equal(
        app.messageForOutcome(lang, outcome),
        expected(lang),
        `${lang} message for ${outcome.state}/${outcome.code ?? ''}`,
      );
    }
  }
});

// -- DOM-level: the history view stays visible after every outcome -----------

const HISTORY_ROWS = [
  { calculation_id: ID, operator: '*', left: '7', right: '8', result: '56', created_at: '2026-12-28T12:00:00Z' },
  { calculation_id: ID, operator: '-', left: '2', right: '9', result: '-7', created_at: '2026-12-28T11:00:00Z' },
];

function rowTexts(el) {
  const rows = el['history-list'].children;
  return rows.map((row) => row.textContent);
}

function makeUiEnv({ post, polls, lang = 'en' }) {
  const document = makeDocument();
  const storage = makeStorage(lang === 'de' ? { 'webui-language': 'de' } : {});
  let pollIndex = 0;
  const fetch = makeFetch((method, url) => {
    if (url === '/api/session') {
      return makeResponse(200, { sub: 'user-1', name: 'Ada', role: 'user' });
    }
    if (url === '/api/history') return makeResponse(200, HISTORY_ROWS);
    if (method === 'POST' && url === '/api/calculate') return post();
    if (url.startsWith('/api/results/')) {
      const factory = polls[Math.min(pollIndex, polls.length - 1)];
      pollIndex += 1;
      return factory();
    }
    throw new Error(`unexpected request: ${method} ${url}`);
  });
  return { document, fetch, storage, sleep: makeSleep() };
}

async function submitAndSettle(env) {
  const el = env.document.elements;
  el['operand-left'].value = '-7';
  el['operand-right'].value = '2';
  el.operator.value = '/';
  const before = rowTexts(el);
  const { prevented } = fire(el['calc-form'], 'submit');
  assert.ok(prevented, 'submit handler must call preventDefault()');
  await settle();
  return { before, el };
}

const DOM_CASES = [
  ['done', { post: accepted, polls: [() => done('-3')] }, (l) => `${app.t(l, 'result')}: -3`],
  ['overloaded', { post: () => makeResponse(503, { detail: 'Backpressure limit reached.', code: 'OVERLOADED' }), polls: [() => done('1')] }, (l) => app.t(l, 'overloaded')],
  ['validation', { post: () => makeResponse(400, { detail: 'invalid input', code: 'INVALID_OPERAND' }), polls: [() => done('1')] }, (l) => app.t(l, 'invalidOperand')],
  ['error', { post: accepted, polls: [() => makeResponse(200, { calculation_id: ID, status: 'error', error: { code: 'DIVISION_BY_ZERO', detail: 'Operand must not be zero.' } })] }, (l) => app.t(l, 'divisionByZero')],
  ['timeout', { post: accepted, polls: [pending504] }, (l) => app.t(l, 'timeout')],
];

for (const [name, routes, expected] of DOM_CASES) {
  test(`AC2: after ${name} the status is localized and the history view stays visible`, async function () {
    const env = makeUiEnv(routes);
    await app.init(env);
    await settle();
    const { before, el } = await submitAndSettle(env);
    assert.equal(el.status.textContent, expected('en'));
    assert.equal(el.history.hidden, false, 'history section must stay visible');
    assert.ok(before.length > 0, 'fixture must render rows before the outcome');
    assert.deepEqual(rowTexts(el), before, 'history rows must not be cleared by the outcome');
  });
}

test('AC2: timeout status is shown in German when German is selected', async () => {
  const env = makeUiEnv({ post: accepted, polls: [pending504], lang: 'de' });
  await app.init(env);
  await settle();
  const { el } = await submitAndSettle(env);
  assert.equal(el.status.textContent, app.translations.de.timeout);
  assert.notEqual(el.status.textContent, app.translations.en.timeout);
  assert.equal(el.history.hidden, false);
});

// -- Failure paths (Paladin F1): network errors and non-JSON responses -------
// A rejecting fetch or a throwing res.json() must surface as a visible,
// localized error state. #status must never stay stuck on 'pending', the
// calculator and the history view stay usable, and no unhandled promise
// rejection may escape the submit handler (node:test fails the run on one).

const brokenJsonResponse = (status) => ({
  status,
  headers: { get: () => null },
  json: async () => { throw new SyntaxError('Unexpected token: not JSON'); },
});

async function assertVisibleErrorState(env, lang) {
  const { before, el } = await submitAndSettle(env);
  assert.ok(before.length > 0, 'fixture must render rows before the outcome');
  assert.notEqual(
    el.status.textContent,
    app.translations[lang].pending,
    'status must not stay stuck on the pending message',
  );
  assert.equal(
    el.status.textContent,
    app.translations[lang].calculationFailed,
    'a localized generic error message must be shown',
  );
  assert.equal(el.calculator.hidden, false, 'calculator must stay visible');
  assert.equal(el['login-gate'].hidden, true, 'a network error is not a logout');
  assert.equal(el.history.hidden, false, 'history section must stay visible');
  assert.deepEqual(rowTexts(el), before, 'history rows must not be cleared by the failure');
}

test('AC2/F1: network failure on POST shows a localized error instead of stuck pending', async function () {
  const env = makeUiEnv({ post: () => { throw new TypeError('network down'); }, polls: [() => done('1')] });
  await app.init(env);
  await settle();
  await assertVisibleErrorState(env, 'en');
});

test('AC2/F1: network failure on POST shows the German error message when German is selected', async function () {
  const env = makeUiEnv({ post: () => { throw new TypeError('network down'); }, polls: [() => done('1')], lang: 'de' });
  await app.init(env);
  await settle();
  await assertVisibleErrorState(env, 'de');
});

test('AC2/F1: a non-JSON 202 body shows a localized error instead of stuck pending', async function () {
  const env = makeUiEnv({ post: () => brokenJsonResponse(202), polls: [() => done('1')] });
  await app.init(env);
  await settle();
  await assertVisibleErrorState(env, 'en');
});

test('AC2/F1: network failure during polling shows a localized error instead of stuck pending', async function () {
  const env = makeUiEnv({ post: accepted, polls: [() => { throw new TypeError('connection reset'); }] });
  await app.init(env);
  await settle();
  await assertVisibleErrorState(env, 'en');
});

test('AC2/F1: a non-JSON poll body shows a localized error instead of stuck pending', async function () {
  const env = makeUiEnv({ post: accepted, polls: [() => brokenJsonResponse(200)] });
  await app.init(env);
  await settle();
  await assertVisibleErrorState(env, 'en');
});
