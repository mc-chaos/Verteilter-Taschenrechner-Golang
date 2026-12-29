// Pinned WebUI contract for TASK-34.11 (implementation: warden, webui/app.js).
//
// This file documents the exact interface the tests in this directory expect.
// warden must implement webui/index.html, webui/styles.css and webui/app.js
// against this contract WITHOUT changing the tests.
//
// == webui/app.js module format ==
// - ES module with named exports. The browser loads it via
//   <script type="module" src="app.js">. Node >= 22.7 detects ESM syntax in
//   .js files without a package.json (no manifest is allowed in this lane).
// - Importing the module MUST NOT touch browser globals (no side effects at
//   import time). Auto-init is allowed only behind the guard
//   `typeof window !== 'undefined' && typeof document !== 'undefined'`.
//
// == Exported constants (exact values) ==
// - LANGUAGE_STORAGE_KEY = 'webui-language'
// - POLL_INTERVAL_MS     = 500
// - POLL_TIMEOUT_MS      = 5000
// - TRACE_HEADER         = 'X-Trace-Id'   (header contract for TASK-34.12:
//   the frontend/nginx may expose the trace id in the response header
//   'X-Trace-Id'; W3C 'traceparent' is the pinned fallback carrier.)
//
// == Exported data ==
// - translations: { en: {...}, de: {...} }. Both languages have the IDENTICAL
//   key set, every value is a non-empty string. REQUIRED_KEYS below must all
//   be present (extra keys allowed). translations.en.projectName and
//   translations.de.projectName are exactly 'Verteilter Taschenrechner'.
//   For every other key the EN and DE values must differ (no untranslated
//   copy-through, NFR-009). Sole exception: 'operator' may be identical in
//   both languages (same spelling in EN and DE).
//
// == Exported pure functions ==
// - t(lang, key): returns translations[lang][key]; throws Error for an
//   unknown language or key (never silently returns the key).
// - loadLanguage(storage): 'de' iff storage.getItem(LANGUAGE_STORAGE_KEY)
//   === 'de', otherwise 'en' (English default, invalid values fall back).
// - saveLanguage(storage, lang): storage.setItem(LANGUAGE_STORAGE_KEY, lang).
// - newTraceId(): fresh 32-char lowercase hex string, unique per call
//   (AB2.4: a new transaction/tab/session starts a new trace id).
// - traceIdFromTraceparent(value): extracts the 32-hex trace-id field from a
//   W3C traceparent '00-<32hex>-<16hex>-<2hex>'; returns null for malformed
//   values and for an all-zero trace-id.
// - messageForOutcome(lang, outcome): localized status message, exactly:
//     {state:'done', result}        : `${t(lang,'result')}: ${result}`
//     {state:'pending'}             : t(lang,'pending')
//     {state:'timeout'}             : t(lang,'timeout')
//     {state:'overloaded'}          : t(lang,'overloaded')   (retry hint)
//     {state:'validation', code}    : INVALID_REQUEST  -> t(lang,'invalidRequest')
//                                     INVALID_OPERAND  -> t(lang,'invalidOperand')
//                                     INVALID_OPERATOR -> t(lang,'invalidOperator')
//                                     unknown code     -> t(lang,'calculationFailed')
//     {state:'error', code}         : DIVISION_BY_ZERO -> t(lang,'divisionByZero')
//                                     NOT_FOUND        -> t(lang,'notFound')
//                                     TIMEOUT          -> t(lang,'timeout')
//                                     other            -> t(lang,'calculationFailed')
//     {state:'unauthenticated'}     : t(lang,'signIn')
//
// == calculate(deps, input) — calculator flow, browser-independent ==
// deps = { fetch, sleep, traceId }; input = { operator, left, right }
// (operands are decimal strings, sent verbatim).
// 1. POST '/api/calculate' with headers (plain object)
//    { 'Content-Type': 'application/json', 'X-Trace-Id': deps.traceId }
//    and body JSON.stringify({ operator, left, right }) — exactly these
//    three fields. No sleep before the POST.
// 2. POST responses:
//    401                  : { state:'unauthenticated' } (no polling)
//    400                  : { state:'validation', code } (body.code)
//    503 code OVERLOADED  : { state:'overloaded', code:'OVERLOADED' }
//    other non-202        : { state:'error', code: body.code ?? 'INTERNAL_ERROR',
//                             detail: body.detail ?? '' }
//    202                  : poll (body.calculation_id).
// 3. Polling: repeat at most POLL_TIMEOUT_MS / POLL_INTERVAL_MS = 10 times:
//    await deps.sleep(500), then GET `/api/results/${calculation_id}` with
//    header 'X-Trace-Id'. Sleep happens BEFORE each poll; total requested
//    sleep is exactly 5000 ms at the deadline; no sleep and no request after
//    the deadline or after a terminal response.
//    Poll responses:
//    200 status done      : { state:'done', result, calculation_id } STOP
//    200 status error     : { state:'error', code, detail } (body.error) STOP
//    200 status timeout   : { state:'timeout' } STOP
//    404                  : { state:'error', code:'NOT_FOUND', detail } STOP
//    401                  : { state:'unauthenticated' } STOP
//    504 code TIMEOUT     : not terminal; keep polling until the 5 s
//                           deadline, then { state:'timeout' } (FR-016:
//                           the UI's own deadline governs the timeout state)
//    other                : { state:'error', code: body.code ?? 'INTERNAL_ERROR',
//                             detail: body.detail ?? '' } STOP
// 4. Failure paths (Paladin F1): if deps.fetch rejects (network error) or a
//    response body is not valid JSON (json() throws) at ANY step (POST or
//    poll), the rejection must not escape: the submit handler in init must
//    catch it and render a visible error state. The displayed message is
//    t(lang,'calculationFailed') (generic error mapping); #status must never
//    remain at t(lang,'pending'); calculator and history stay visible and
//    unchanged; no unhandled promise rejection may escape the handler.
//
// == init(env) — DOM wiring, returns Promise<handle> ==
// env = { document, fetch, storage, sleep }. fetch(url, options) uses a
// plain-object headers map and options.method (default 'GET'); responses
// are { status, headers: { get(name) } (case-insensitive), json() }.
// handle = { traceId, language }; handle.language reflects the current
// language after a toggle, handle.traceId is constant for the init run.
//
// Required element ids (document.getElementById), all present in index.html:
//   app, project-name, lang-toggle, login-gate, login-gate-message,
//   login-link, calculator, signed-in-as, session-name, session-role,
//   logout-link, calc-form, label-left, operand-left, label-right,
//   operand-right, label-operator, operator, calculate-button, status,
//   history, history-title, history-list, admin-history,
//   admin-history-title, admin-history-list
//
// Behavior:
// - Trace adoption (AB2.2/AB2.3/AB2.4): non-empty root attribute
//   app[data-trace-id] wins and is sent as 'X-Trace-Id' on EVERY API request
//   including /api/session. Otherwise the id is adopted from the FIRST
//   response: header 'X-Trace-Id', else 'traceparent' (trace-id field), else
//   newTraceId(). Every request after adoption carries the id; a fresh init
//   (new tab/session) generates a fresh id and never reuses the old one.
// - Language: loadLanguage(env.storage) at start; English default. The
//   'lang-toggle' click listener switches en/de, calls saveLanguage and
//   re-renders ALL visible texts, placeholders and the current status
//   message. Label texts come from translations[lang] (id maps to key):
//     project-name: projectName, login-link: signIn, logout-link: signOut,
//     login-gate-message: loginGateMessage, signed-in-as: signedInAs,
//     label-left: leftOperand, label-right: rightOperand,
//     label-operator: operator, calculate-button: calculate,
//     history-title: history, admin-history-title: adminHistory,
//     lang-toggle: switchToGerman (when lang=en) / switchToEnglish (de),
//     operand-left placeholder attr: leftPlaceholder,
//     operand-right placeholder attr: rightPlaceholder,
//     session-role: roleAdmin (role admin) / roleUser (role user).
// - Login gate (ADR-013): init fetches GET '/api/session' first.
//   401 or network error: login-gate.hidden=false, calculator.hidden=true,
//   login-link.href='/auth/login', NO error text in #status (401 is a normal
//   state), no /api/calculate or /api/history requests.
//   200: login-gate.hidden=true, calculator.hidden=false,
//   session-name.textContent=session.name, session-role localized,
//   logout-link.href='/auth/logout'.
// - History: after session 200, GET '/api/history'; rows rendered via
//   history-list.replaceChildren(...) with row.textContent exactly
//   `${left} ${operator} ${right} = ${result}`; empty list renders one row
//   with t(lang,'historyEmpty'). Role admin additionally fetches
//   '/api/admin/history' (union across owners) and renders rows into
//   admin-history-list with text
//   `${owner_name}: ${left} ${operator} ${right} = ${result}`;
//   admin-history.hidden=false only for admin, true otherwise; non-admin
//   never requests /api/admin/history.
// - Submit: 'submit' listener on calc-form calls event.preventDefault(),
//   reads operand-left.value, operand-right.value, operator.value, sets
//   #status to t(lang,'pending'), runs calculate with env.fetch/env.sleep
//   and the current trace id, then sets #status to
//   messageForOutcome(lang, outcome). The history section and its rows stay
//   visible and unchanged after done/error/overloaded/timeout (AC#2).
//   Outcome unauthenticated: gate shown again, calculator hidden.
//
// == Static assets (AC#1) ==
// - webui/index.html: <html lang="en">, project name 'Verteilter
//   Taschenrechner' visible in the header, all required ids, a
//   <button id="lang-toggle"> with non-empty static label, links
//   styles.css and app.js (module script). No external resources: no
//   src/href starting with http://, https:// or // (no CDNs/frameworks).
// - webui/styles.css: no @import and no external url(...).
// - webui/app.js: no http:// or https:// literal (self-contained, relative
//   API paths only).

export const LANGUAGE_STORAGE_KEY = 'webui-language';
export const TRACE_HEADER = 'X-Trace-Id';
export const POLL_INTERVAL_MS = 500;
export const POLL_TIMEOUT_MS = 5000;

export const REQUIRED_KEYS = [
  'projectName', 'signIn', 'signOut', 'loginGateMessage', 'signedInAs',
  'roleUser', 'roleAdmin', 'leftOperand', 'rightOperand', 'operator',
  'leftPlaceholder', 'rightPlaceholder', 'calculate', 'result', 'pending',
  'timeout', 'overloaded', 'invalidRequest', 'invalidOperand',
  'invalidOperator', 'divisionByZero', 'notFound', 'calculationFailed',
  'history', 'adminHistory', 'owner', 'historyEmpty', 'switchToGerman',
  'switchToEnglish',
];

export const REQUIRED_IDS = [
  'app', 'project-name', 'lang-toggle', 'login-gate', 'login-gate-message',
  'login-link', 'calculator', 'signed-in-as', 'session-name', 'session-role',
  'logout-link', 'calc-form', 'label-left', 'operand-left', 'label-right',
  'operand-right', 'label-operator', 'operator', 'calculate-button',
  'status', 'history', 'history-title', 'history-list', 'admin-history',
  'admin-history-title', 'admin-history-list',
];

export const appModuleUrl = new URL('../../../webui/app.js', import.meta.url);
export const webuiDirUrl = new URL('../../../webui/', import.meta.url);

// -- Fake storage (localStorage contract: getItem/setItem) -------------------
export function makeStorage(initial = {}) {
  const data = { ...initial };
  return {
    getItem: (k) => (k in data ? data[k] : null),
    setItem: (k, v) => { data[k] = String(v); },
    _data: data,
  };
}

// -- Fake DOM ----------------------------------------------------------------
export function makeElement(id = '') {
  return {
    id,
    textContent: '',
    hidden: false,
    value: '',
    href: '',
    children: [],
    attrs: {},
    listeners: {},
    getAttribute(name) { return name in this.attrs ? this.attrs[name] : null; },
    setAttribute(name, value) { this.attrs[name] = String(value); },
    addEventListener(type, fn) { this.listeners[type] = fn; },
    appendChild(node) { this.children.push(node); return node; },
    replaceChildren(...nodes) { this.children = [...nodes]; },
  };
}

export function makeDocument(ids = REQUIRED_IDS) {
  const elements = {};
  for (const id of ids) elements[id] = makeElement(id);
  return {
    elements,
    getElementById(id) { return id in elements ? elements[id] : null; },
    createElement(tag) { return makeElement(''); },
  };
}

// Fire a registered listener; returns whatever the handler returns.
export function fire(el, type) {
  const fn = el.listeners[type];
  if (typeof fn !== 'function') {
    throw new Error(`no '${type}' listener registered on #${el.id}`);
  }
  let prevented = false;
  const result = fn({ preventDefault() { prevented = true; } });
  return { result, prevented };
}

// -- Fake fetch --------------------------------------------------------------
// handler(method, url, options) returns a response-like; calls are recorded.
export function makeFetch(handler) {
  const calls = [];
  const fn = async (url, options = {}) => {
    const method = options.method ?? 'GET';
    const headers = options.headers ?? {};
    calls.push({ method, url, headers, body: options.body });
    return handler(method, url, options);
  };
  fn.calls = calls;
  return fn;
}

export function makeResponse(status, body = {}, headers = {}) {
  const lower = {};
  for (const [k, v] of Object.entries(headers)) lower[k.toLowerCase()] = v;
  return {
    status,
    headers: { get: (name) => lower[String(name).toLowerCase()] ?? null },
    json: async () => body,
  };
}

// -- Fake sleep: records requested delays, resolves immediately --------------
export function makeSleep(log = []) {
  const fn = async (ms) => { log.push(['sleep', ms]); };
  fn.log = log;
  return fn;
}

// Let queued microtasks/timers settle (all fakes resolve synchronously).
export async function settle(rounds = 200) {
  for (let i = 0; i < rounds; i += 1) {
    await new Promise((resolve) => setImmediate(resolve));
  }
}

export const HEX32 = /^[0-9a-f]{32}$/;
