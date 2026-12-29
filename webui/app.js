// Verteilter Taschenrechner — bilingual static WebUI.
//
// ES module with no side effects at import time (Node import must work
// without a browser). All exported functions are browser-independent so the
// Node test suites can drive them with a fake DOM, fetch, storage and sleep.

export const LANGUAGE_STORAGE_KEY = 'webui-language';
export const TRACE_HEADER = 'X-Trace-Id';
export const POLL_INTERVAL_MS = 500;
export const POLL_TIMEOUT_MS = 5000;

export const translations = {
  en: {
    projectName: 'Verteilter Taschenrechner',
    signIn: 'Sign in',
    signOut: 'Sign out',
    loginGateMessage: 'Please sign in to use the calculator.',
    signedInAs: 'Signed in as',
    roleUser: 'User',
    roleAdmin: 'Administrator',
    leftOperand: 'Left operand',
    rightOperand: 'Right operand',
    operator: 'Operator',
    leftPlaceholder: 'e.g. 42',
    rightPlaceholder: 'e.g. 7',
    calculate: 'Calculate',
    result: 'Result',
    pending: 'Calculating …',
    timeout: 'The calculation timed out.',
    overloaded: 'The service is overloaded. Please try again later.',
    invalidRequest: 'The request is invalid.',
    invalidOperand: 'One of the operands is invalid.',
    invalidOperator: 'The operator is invalid.',
    divisionByZero: 'Division by zero is not allowed.',
    notFound: 'The result could not be found.',
    calculationFailed: 'The calculation failed.',
    history: 'History',
    adminHistory: 'History (all users)',
    owner: 'Owner',
    historyEmpty: 'No calculations yet.',
    switchToGerman: 'Deutsch',
    switchToEnglish: 'Switch to English',
  },
  de: {
    projectName: 'Verteilter Taschenrechner',
    signIn: 'Anmelden',
    signOut: 'Abmelden',
    loginGateMessage: 'Bitte melden Sie sich an, um den Rechner zu verwenden.',
    signedInAs: 'Angemeldet als',
    roleUser: 'Benutzer',
    roleAdmin: 'Verwalter',
    leftOperand: 'Linker Operand',
    rightOperand: 'Rechter Operand',
    operator: 'Operator',
    leftPlaceholder: 'z. B. 42',
    rightPlaceholder: 'z. B. 7',
    calculate: 'Berechnen',
    result: 'Ergebnis',
    pending: 'Berechnung läuft …',
    timeout: 'Die Berechnung hat die Zeit überschritten.',
    overloaded: 'Der Dienst ist überlastet. Bitte versuchen Sie es später erneut.',
    invalidRequest: 'Die Anfrage ist ungültig.',
    invalidOperand: 'Einer der Operanden ist ungültig.',
    invalidOperator: 'Der Operator ist ungültig.',
    divisionByZero: 'Division durch null ist nicht erlaubt.',
    notFound: 'Das Ergebnis wurde nicht gefunden.',
    calculationFailed: 'Die Berechnung ist fehlgeschlagen.',
    history: 'Verlauf',
    adminHistory: 'Verlauf (alle Benutzer)',
    owner: 'Eigentümer',
    historyEmpty: 'Noch keine Berechnungen.',
    switchToGerman: 'Auf Deutsch wechseln',
    switchToEnglish: 'English',
  },
};

export function t(lang, key) {
  const dict = translations[lang];
  if (!dict) {
    throw new Error(`unknown language: ${lang}`);
  }
  const value = dict[key];
  if (typeof value !== 'string') {
    throw new Error(`unknown key: ${key}`);
  }
  return value;
}

export function loadLanguage(storage) {
  return storage.getItem(LANGUAGE_STORAGE_KEY) === 'de' ? 'de' : 'en';
}

export function saveLanguage(storage, lang) {
  storage.setItem(LANGUAGE_STORAGE_KEY, lang);
}

function randomBytes(n) {
  if (typeof globalThis.crypto === 'object' && globalThis.crypto !== null
      && typeof globalThis.crypto.getRandomValues === 'function') {
    const buf = new Uint8Array(n);
    globalThis.crypto.getRandomValues(buf);
    return buf;
  }
  const buf = new Uint8Array(n);
  for (let i = 0; i < n; i += 1) {
    buf[i] = Math.floor(Math.random() * 256);
  }
  return buf;
}

export function newTraceId() {
  const bytes = randomBytes(16);
  let hex = '';
  for (const byte of bytes) {
    hex += byte.toString(16).padStart(2, '0');
  }
  return hex;
}

const TRACEPARENT_RE = /^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$/;

export function traceIdFromTraceparent(value) {
  if (typeof value !== 'string') {
    return null;
  }
  const match = TRACEPARENT_RE.exec(value);
  if (!match) {
    return null;
  }
  const traceId = match[1];
  if (/^0{32}$/.test(traceId)) {
    return null;
  }
  return traceId;
}

export function messageForOutcome(lang, outcome) {
  switch (outcome.state) {
    case 'done':
      return `${t(lang, 'result')}: ${outcome.result}`;
    case 'pending':
      return t(lang, 'pending');
    case 'timeout':
      return t(lang, 'timeout');
    case 'overloaded':
      return t(lang, 'overloaded');
    case 'validation':
      if (outcome.code === 'INVALID_REQUEST') return t(lang, 'invalidRequest');
      if (outcome.code === 'INVALID_OPERAND') return t(lang, 'invalidOperand');
      if (outcome.code === 'INVALID_OPERATOR') return t(lang, 'invalidOperator');
      return t(lang, 'calculationFailed');
    case 'error':
      if (outcome.code === 'DIVISION_BY_ZERO') return t(lang, 'divisionByZero');
      if (outcome.code === 'NOT_FOUND') return t(lang, 'notFound');
      if (outcome.code === 'TIMEOUT') return t(lang, 'timeout');
      return t(lang, 'calculationFailed');
    case 'unauthenticated':
      return t(lang, 'signIn');
    default:
      return t(lang, 'calculationFailed');
  }
}

function outcomeToDataState(outcome) {
  switch (outcome.state) {
    case 'done':
      return 'success';
    default:
      return outcome.state;
  }
}

async function pollResult(fetch, sleep, traceId, calculationId) {
  const maxPolls = POLL_TIMEOUT_MS / POLL_INTERVAL_MS;
  for (let i = 0; i < maxPolls; i += 1) {
    await sleep(POLL_INTERVAL_MS);
    const res = await fetch(`/api/results/${calculationId}`, {
      method: 'GET',
      headers: { [TRACE_HEADER]: traceId },
    });
    if (res.status === 200) {
      const body = await res.json();
      if (body.status === 'done') {
        return { state: 'done', result: body.result, calculation_id: body.calculation_id };
      }
      if (body.status === 'error') {
        return { state: 'error', code: body.error.code, detail: body.error.detail };
      }
      if (body.status === 'timeout') {
        return { state: 'timeout' };
      }
      return { state: 'error', code: body.code ?? 'INTERNAL_ERROR', detail: body.detail ?? '' };
    }
    if (res.status === 404) {
      const body = await res.json();
      return { state: 'error', code: 'NOT_FOUND', detail: body.detail ?? '' };
    }
    if (res.status === 401) {
      return { state: 'unauthenticated' };
    }
    if (res.status === 504) {
      const body = await res.json();
      if (body.code === 'TIMEOUT') {
        continue;
      }
      return { state: 'error', code: body.code ?? 'INTERNAL_ERROR', detail: body.detail ?? '' };
    }
    const body = await res.json();
    return { state: 'error', code: body.code ?? 'INTERNAL_ERROR', detail: body.detail ?? '' };
  }
  return { state: 'timeout' };
}

export async function calculate(deps, input) {
  const { fetch, sleep, traceId } = deps;
  const postRes = await fetch('/api/calculate', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', [TRACE_HEADER]: traceId },
    body: JSON.stringify({ operator: input.operator, left: input.left, right: input.right }),
  });

  if (postRes.status === 401) {
    return { state: 'unauthenticated' };
  }

  if (postRes.status === 400) {
    const body = await postRes.json();
    return { state: 'validation', code: body.code };
  }

  if (postRes.status === 202) {
    const accepted = await postRes.json();
    return pollResult(fetch, sleep, traceId, accepted.calculation_id);
  }

  const body = await postRes.json();
  if (postRes.status === 503 && body.code === 'OVERLOADED') {
    return { state: 'overloaded', code: 'OVERLOADED' };
  }
  return { state: 'error', code: body.code ?? 'INTERNAL_ERROR', detail: body.detail ?? '' };
}

export async function init(env) {
  const { document, fetch, storage, sleep } = env;
  const $ = (id) => document.getElementById(id);

  let language = loadLanguage(storage);
  let traceId = null;
  let session = null;
  let lastOutcome = null;

  const rootTraceId = $('app') && $('app').getAttribute
    ? $('app').getAttribute('data-trace-id')
    : null;
  if (rootTraceId && rootTraceId.trim() !== '') {
    traceId = rootTraceId.trim();
  }

  async function apiFetch(url, options = {}) {
    const method = options.method ?? 'GET';
    const headers = { ...(options.headers ?? {}) };
    if (traceId) {
      headers[TRACE_HEADER] = traceId;
    }
    const res = await fetch(url, { ...options, method, headers });
    if (!traceId) {
      const viaHeader = res.headers.get(TRACE_HEADER);
      if (viaHeader) {
        traceId = viaHeader;
      } else {
        const traceparent = res.headers.get('traceparent');
        const parsed = traceparent ? traceIdFromTraceparent(traceparent) : null;
        traceId = parsed || newTraceId();
      }
    }
    return res;
  }

  function renderRole() {
    const el = $('session-role');
    if (el && session) {
      el.textContent = session.role === 'admin'
        ? t(language, 'roleAdmin')
        : t(language, 'roleUser');
    }
  }

  function setOutcomeStatus(outcome) {
    lastOutcome = outcome;
    const status = $('status');
    if (status) {
      status.textContent = messageForOutcome(language, outcome);
      status.setAttribute('data-state', outcomeToDataState(outcome));
    }
  }

  function renderStatus() {
    if (lastOutcome) {
      setOutcomeStatus(lastOutcome);
    }
  }

  function render() {
    const setText = (id, key) => {
      const el = $(id);
      if (el) el.textContent = t(language, key);
    };
    setText('project-name', 'projectName');
    setText('login-link', 'signIn');
    setText('logout-link', 'signOut');
    setText('login-gate-message', 'loginGateMessage');
    setText('signed-in-as', 'signedInAs');
    setText('label-left', 'leftOperand');
    setText('label-right', 'rightOperand');
    setText('label-operator', 'operator');
    setText('calculate-button', 'calculate');
    setText('history-title', 'history');
    setText('admin-history-title', 'adminHistory');

    const toggle = $('lang-toggle');
    if (toggle) {
      toggle.textContent = language === 'en'
        ? t('en', 'switchToGerman')
        : t('de', 'switchToEnglish');
    }

    const left = $('operand-left');
    if (left) left.setAttribute('placeholder', t(language, 'leftPlaceholder'));
    const right = $('operand-right');
    if (right) right.setAttribute('placeholder', t(language, 'rightPlaceholder'));

    renderRole();
    renderStatus();
  }

  function renderOwnHistory(rows) {
    const list = $('history-list');
    if (!list) return;
    const nodes = [];
    if (!rows || rows.length === 0) {
      const row = document.createElement('li');
      row.textContent = t(language, 'historyEmpty');
      nodes.push(row);
    } else {
      for (const entry of rows) {
        const row = document.createElement('li');
        row.textContent = `${entry.left} ${entry.operator} ${entry.right} = ${entry.result}`;
        nodes.push(row);
      }
    }
    list.replaceChildren(...nodes);
  }

  function renderAdminHistory(rows) {
    const list = $('admin-history-list');
    if (!list) return;
    const nodes = [];
    for (const entry of rows) {
      const row = document.createElement('li');
      row.textContent = `${entry.owner_name}: ${entry.left} ${entry.operator} ${entry.right} = ${entry.result}`;
      nodes.push(row);
    }
    list.replaceChildren(...nodes);
  }

  const handle = {
    get traceId() {
      return traceId;
    },
    get language() {
      return language;
    },
  };

  const toggle = $('lang-toggle');
  if (toggle) {
    toggle.addEventListener('click', () => {
      language = language === 'en' ? 'de' : 'en';
      saveLanguage(storage, language);
      render();
    });
  }

  const loginLink = $('login-link');
  if (loginLink) loginLink.href = '/auth/login';
  const logoutLink = $('logout-link');
  if (logoutLink) logoutLink.href = '/auth/logout';

  try {
    const res = await apiFetch('/api/session');
    session = res.status === 200 ? await res.json() : null;
  } catch {
    session = null;
  }

  if (!session) {
    $('login-gate').hidden = false;
    $('calculator').hidden = true;
    render();
    return handle;
  }

  $('login-gate').hidden = true;
  $('calculator').hidden = false;
  $('session-name').textContent = session.name;
  render();

  try {
    const res = await apiFetch('/api/history');
    if (res.status === 200) {
      renderOwnHistory(await res.json());
    }
  } catch {
    // History is non-critical; leave it empty on failure.
  }
  $('history').hidden = false;

  if (session.role === 'admin') {
    try {
      const res = await apiFetch('/api/admin/history');
      if (res.status === 200) {
        renderAdminHistory(await res.json());
      }
    } catch {
      // Admin history is non-critical; leave it empty on failure.
    }
    $('admin-history').hidden = false;
  } else {
    $('admin-history').hidden = true;
  }

  const form = $('calc-form');
  if (form) {
    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      const operator = $('operator').value;
      const left = $('operand-left').value;
      const right = $('operand-right').value;
      const status = $('status');
      status.textContent = t(language, 'pending');
      status.setAttribute('data-state', 'pending');
      let outcome;
      try {
        outcome = await calculate(
          { fetch, sleep, traceId: handle.traceId },
          { operator, left, right },
        );
      } catch {
        // Network error or a malformed (non-JSON) response: surface a
        // localized generic error instead of leaving the status stuck.
        outcome = { state: 'error', code: 'INTERNAL_ERROR' };
      }
      if (outcome.state === 'unauthenticated') {
        $('login-gate').hidden = false;
        $('calculator').hidden = true;
      }
      setOutcomeStatus(outcome);
    });
  }

  return handle;
}

// Auto-start only in a real browser. Node import (tests) has no window and
// must not error or touch DOM globals.
if (typeof window !== 'undefined' && typeof document !== 'undefined') {
  const browserEnv = {
    document,
    fetch: (...args) => window.fetch(...args),
    storage: window.localStorage,
    sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  };
  init(browserEnv).catch(() => {});
}
