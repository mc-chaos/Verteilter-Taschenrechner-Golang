'use strict';

/*
 * Verteilter Taschenrechner - static frontend logic.
 * No build step, no dependencies, no inline script. Every string that the
 * user can see lives in MESSAGES and is switched by the language toggle.
 */
(function () {
  var STORAGE_KEY = 'verteilter-taschenrechner.lang';
  var LANGUAGES = ['en', 'de'];
  var POLL_INTERVAL_MS = 500;
  var POLL_DEADLINE_MS = 5000;
  var HEALTH_INTERVAL_MS = 20000;
  var REQUEST_TIMEOUT_MS = 8000;
  var OPERATOR_GLYPHS = { '+': '+', '-': '\u2212', '*': '\u00d7', '/': '\u00f7' };

  var MESSAGES = {
    en: {
      app: {
        projectLabel: 'Project',
        eyebrow: 'Distributed integer calculator',
        lede: 'Two integers, one operator. The result is computed in the background and kept in the list.'
      },
      a11y: { skip: 'Skip to the calculator' },
      calculator: { title: 'Calculator' },
      form: {
        legendOperator: 'Operator',
        op: { add: 'Add', subtract: 'Subtract', multiply: 'Multiply', divide: 'Divide' },
        left: { label: 'First operand', placeholder: 'e.g. 42' },
        right: { label: 'Second operand', placeholder: 'e.g. -7' },
        hint: 'Integers only, at most 100 digits, never zero.',
        submit: 'Calculate',
        submitting: 'Calculating\u2026'
      },
      result: {
        idleHint: 'The result appears here.',
        pending: 'Waiting for the result\u2026',
        timeout: 'No result within five seconds.',
        failed: 'The calculation failed.'
      },
      health: {
        checking: 'Checking services\u2026',
        ok: 'All services available',
        down: 'A service is unavailable'
      },
      lang: { label: 'Language' },
      gate: {
        title: 'Sign in to calculate',
        text: 'The calculator is only available to signed-in users. Sign in with your account to calculate and keep your results.',
        action: 'Sign in'
      },
      account: { label: 'Account', signIn: 'Sign in', signOut: 'Sign out', role: 'Role' },
      error: { code: 'Code', detailLabel: 'Server message' },
      log: {
        title: 'History',
        refresh: 'Refresh',
        retention: 'The last ten calculations are kept.',
        empty: 'No calculations yet.',
        loading: 'Loading the list\u2026',
        error: 'The list could not be loaded.'
      },
      footer: { note: 'Integers only. Division truncates toward zero.' },
      errors: {
        INVALID_REQUEST: 'The request was not understood.',
        INVALID_OPERAND: 'The operands are not valid. Use integers of one to one hundred digits and never zero.',
        INVALID_OPERATOR: 'The operator is not supported.',
        NOT_FOUND: 'This calculation is unknown.',
        TIMEOUT: 'No result within the waiting window.',
        OVERLOADED: 'The service is busy. Please try again in a moment.',
        UNAVAILABLE: 'A service is currently unavailable.',
        INTERNAL_ERROR: 'An unexpected error occurred.',
        NETWORK: 'The service could not be reached.',
        UNKNOWN: 'The request failed.'
      }
    },
    de: {
      app: {
        projectLabel: 'Projekt',
        eyebrow: 'Verteilter Ganzzahl-Rechner',
        lede: 'Zwei ganze Zahlen, ein Operator. Das Ergebnis wird im Hintergrund berechnet und im Verlauf aufbewahrt.'
      },
      a11y: { skip: 'Zum Rechner springen' },
      calculator: { title: 'Rechner' },
      form: {
        legendOperator: 'Operator',
        op: { add: 'Addieren', subtract: 'Subtrahieren', multiply: 'Multiplizieren', divide: 'Dividieren' },
        left: { label: 'Erster Operand', placeholder: 'z. B. 42' },
        right: { label: 'Zweiter Operand', placeholder: 'z. B. -7' },
        hint: 'Nur ganze Zahlen, h\u00f6chstens 100 Stellen, niemals null.',
        submit: 'Berechnen',
        submitting: 'Wird berechnet\u2026'
      },
      result: {
        idleHint: 'Das Ergebnis erscheint hier.',
        pending: 'Warte auf das Ergebnis\u2026',
        timeout: 'Kein Ergebnis innerhalb von f\u00fcnf Sekunden.',
        failed: 'Die Berechnung ist fehlgeschlagen.'
      },
      health: {
        checking: 'Dienste werden gepr\u00fcft\u2026',
        ok: 'Alle Dienste erreichbar',
        down: 'Ein Dienst ist nicht erreichbar'
      },
      lang: { label: 'Sprache' },
      gate: {
        title: 'Zum Rechnen anmelden',
        text: 'Der Rechner steht nur angemeldeten Nutzern zur Verf\u00fcgung. Melden Sie sich mit Ihrem Konto an, um zu rechnen und Ihre Ergebnisse zu speichern.',
        action: 'Anmelden'
      },
      account: { label: 'Konto', signIn: 'Anmelden', signOut: 'Abmelden', role: 'Rolle' },
      error: { code: 'Code', detailLabel: 'Meldung des Servers' },
      log: {
        title: 'Verlauf',
        refresh: 'Aktualisieren',
        retention: 'Die letzten zehn Berechnungen werden aufbewahrt.',
        empty: 'Noch keine Berechnungen.',
        loading: 'Verlauf wird geladen\u2026',
        error: 'Der Verlauf konnte nicht geladen werden.'
      },
      footer: { note: 'Nur ganze Zahlen. Die Division schneidet zur Null hin ab.' },
      errors: {
        INVALID_REQUEST: 'Die Anfrage konnte nicht verarbeitet werden.',
        INVALID_OPERAND: 'Die Operanden sind ung\u00fcltig. Bitte ganze Zahlen mit ein bis hundert Stellen und niemals null.',
        INVALID_OPERATOR: 'Der Operator wird nicht unterst\u00fctzt.',
        NOT_FOUND: 'Diese Berechnung ist unbekannt.',
        TIMEOUT: 'Kein Ergebnis im Wartezeitfenster.',
        OVERLOADED: 'Der Dienst ist ausgelastet. Bitte gleich erneut versuchen.',
        UNAVAILABLE: 'Ein Dienst ist derzeit nicht erreichbar.',
        INTERNAL_ERROR: 'Ein unerwarteter Fehler ist aufgetreten.',
        NETWORK: 'Der Dienst war nicht erreichbar.',
        UNKNOWN: 'Die Anfrage ist fehlgeschlagen.'
      }
    }
  };

  var state = {
    lang: 'en',
    busy: false,
    health: 'checking',
    session: { state: 'loading', name: '', role: '' },
    logState: 'idle',
    logEntries: [],
    result: { kind: 'idle', expression: '', value: '', code: '', detail: '' }
  };

  var ui = {};

  function byId(id) {
    return document.getElementById(id);
  }

  function cacheUi() {
    ui.form = byId('calc-form');
    ui.left = byId('operand-left');
    ui.right = byId('operand-right');
    ui.submit = byId('submit');
    ui.submitLabel = byId('submit-label');
    ui.readout = byId('readout');
    ui.readoutExpression = byId('readout-expression');
    ui.readoutValue = byId('readout-value');
    ui.readoutHint = byId('readout-hint');
    ui.alert = byId('alert');
    ui.alertTitle = byId('alert-title');
    ui.alertDetail = byId('alert-detail');
    ui.alertDetailLabel = byId('alert-detail-label');
    ui.alertDetailText = byId('alert-detail-text');
    ui.alertCode = byId('alert-code');
    ui.health = byId('health');
    ui.healthText = byId('health-text');
    ui.langGroup = byId('lang-group');
    ui.langButtons = Array.prototype.slice.call(document.querySelectorAll('[data-lang]'));
    ui.account = byId('account');
    ui.signIn = byId('sign-in');
    ui.main = byId('app-main');
    ui.gate = byId('login-gate');
    ui.skipLink = document.querySelector('.skip-link');
    ui.accountIdentity = byId('account-identity');
    ui.accountName = byId('account-name');
    ui.accountRole = byId('account-role');
    ui.signOut = byId('sign-out');
    ui.refresh = byId('refresh');
    ui.logList = byId('log-list');
    ui.logNote = byId('log-note');
  }

  /* ---------- language ---------- */

  function lookup(lang, path) {
    var parts = path.split('.');
    var node = MESSAGES[lang];
    for (var i = 0; i < parts.length; i += 1) {
      if (!node || typeof node !== 'object') {
        return undefined;
      }
      node = node[parts[i]];
    }
    return node;
  }

  function dict(path) {
    var value = lookup(state.lang, path);
    if (typeof value === 'string') {
      return value;
    }
    var fallback = lookup('en', path);
    return typeof fallback === 'string' ? fallback : path;
  }

  function errorMessage(code) {
    var local = lookup(state.lang, 'errors.' + code);
    if (typeof local === 'string' && local !== '') {
      return local;
    }
    var fallback = lookup('en', 'errors.' + code);
    return typeof fallback === 'string' && fallback !== '' ? fallback : dict('errors.UNKNOWN');
  }

  function applyStaticTranslations() {
    var i;
    var nodes = document.querySelectorAll('[data-i18n]');
    for (i = 0; i < nodes.length; i += 1) {
      nodes[i].textContent = dict(nodes[i].getAttribute('data-i18n'));
    }
    nodes = document.querySelectorAll('[data-i18n-placeholder]');
    for (i = 0; i < nodes.length; i += 1) {
      nodes[i].setAttribute('placeholder', dict(nodes[i].getAttribute('data-i18n-placeholder')));
    }
    nodes = document.querySelectorAll('[data-i18n-aria-label]');
    for (i = 0; i < nodes.length; i += 1) {
      nodes[i].setAttribute('aria-label', dict(nodes[i].getAttribute('data-i18n-aria-label')));
    }
  }

  function renderLanguage() {
    document.documentElement.lang = state.lang;
    ui.langGroup.setAttribute('aria-label', dict('lang.label'));
    ui.langButtons.forEach(function (button) {
      var active = button.getAttribute('data-lang') === state.lang;
      button.setAttribute('aria-pressed', active ? 'true' : 'false');
    });
    setBusy(state.busy);
  }

  function setLanguage(lang) {
    state.lang = LANGUAGES.indexOf(lang) === -1 ? 'en' : lang;
    try {
      window.localStorage.setItem(STORAGE_KEY, state.lang);
    } catch (error) {
      /* Storage can be unavailable; the UI still works without it. */
    }
    applyStaticTranslations();
    renderLanguage();
    renderAccount();
    renderResult();
    renderAlert();
    renderLog();
    renderHealth();
  }

  function storedLanguage() {
    try {
      var value = window.localStorage.getItem(STORAGE_KEY);
      return LANGUAGES.indexOf(value) === -1 ? null : value;
    } catch (error) {
      return null;
    }
  }

  /* ---------- account / session ---------- */

  function anonymousSession() {
    return { state: 'anonymous', name: '', role: '' };
  }

  /* A 401 simply means the visitor is not signed in, so it never renders an
   * alert. The sign-in link stays available for every unresolved case. */
  function renderAccount() {
    var session = state.session;
    var signedIn = session.state === 'signed-in';
    var resolved = session.state !== 'loading';

    ui.account.setAttribute('data-state', session.state);
    ui.account.setAttribute('aria-label', dict('account.label'));
    ui.signIn.hidden = !(resolved && !signedIn);
    ui.accountIdentity.hidden = !signedIn;
    ui.signOut.hidden = !signedIn;
    ui.accountName.textContent = session.name;
    ui.accountName.setAttribute('title', session.name);
    ui.accountRole.textContent = session.role;
    ui.accountRole.hidden = session.role === '';
    if (session.role === '') {
      ui.accountRole.removeAttribute('title');
    } else {
      ui.accountRole.setAttribute('title', dict('account.role') + ': ' + session.role);
    }
    renderGate();
  }

  /* The calculator and its list are only rendered for a signed-in visitor.
   * While the session is still loading neither side is shown, and every
   * unresolved or anonymous state lands on the login gate. */
  function renderGate() {
    var signedIn = state.session.state === 'signed-in';
    var loading = state.session.state === 'loading';
    ui.main.hidden = !signedIn;
    ui.gate.hidden = signedIn || loading;
    if (ui.skipLink) {
      ui.skipLink.setAttribute('href', signedIn ? '#calculator' : '#login-gate');
    }
  }

  function handleUnauthorized() {
    if (state.session.state === 'anonymous' && state.logState === 'idle') {
      return;
    }
    state.session = anonymousSession();
    state.logEntries = [];
    state.logState = 'idle';
    state.busy = false;
    setBusy(false);
    showResult({ kind: 'idle', expression: '', value: '', code: '', detail: '' });
    renderAccount();
    renderLog();
  }

  function applySessionBody(body) {
    var name = body && typeof body.name === 'string' && body.name !== '' ? body.name : '';
    if (name === '' && body && typeof body.sub === 'string') {
      name = body.sub;
    }
    if (name === '') {
      state.session = anonymousSession();
    } else {
      state.session = {
        state: 'signed-in',
        name: name,
        role: body && typeof body.role === 'string' ? body.role : ''
      };
    }
    renderAccount();
  }

  function loadSession() {
    return request('GET', '/api/session').then(function (response) {
      if (response.status === 401) {
        handleUnauthorized();
        return;
      }
      if (response.ok && response.body && typeof response.body === 'object') {
        applySessionBody(response.body);
        return;
      }
      applySessionBody(null);
    }, function () {
      applySessionBody(null);
    });
  }

  /* ---------- result and error ---------- */

  function formatExpression(operator, left, right) {
    return left + ' ' + (OPERATOR_GLYPHS[operator] || operator) + ' ' + right;
  }

  /* Reads a translated string and never returns an empty hint. */
  function nonEmpty(path, fallbackPath) {
    var value = dict(path);
    return value === '' ? dict(fallbackPath) : value;
  }

  function renderResult() {
    var result = state.result;
    var value = '\u2014';
    var hint = '';

    ui.readout.setAttribute('data-kind', result.kind);

    if (result.kind === 'pending') {
      value = '\u2026';
      hint = nonEmpty('result.pending', 'result.failed');
    } else if (result.kind === 'done') {
      value = result.value;
      hint = '';
    } else if (result.kind === 'timeout') {
      hint = nonEmpty('result.timeout', 'result.failed');
    } else if (result.kind === 'error') {
      hint = nonEmpty('result.failed', 'errors.UNKNOWN');
    } else {
      hint = nonEmpty('result.idleHint', 'result.failed');
    }

    ui.readoutExpression.textContent = result.expression;
    ui.readoutExpression.hidden = !result.expression;
    ui.readoutValue.textContent = value;
    ui.readoutValue.classList.toggle('is-long', value.length > 18);
    ui.readoutHint.textContent = hint;
    ui.readoutHint.hidden = !hint;
  }

  function renderAlert() {
    var result = state.result;
    if (result.kind !== 'error') {
      ui.alert.hidden = true;
      return;
    }
    ui.alertTitle.textContent = errorMessage(result.code);
    ui.alertCode.textContent = result.code;
    ui.alertDetailLabel.textContent = dict('error.detailLabel');
    ui.alertDetailText.textContent = result.detail;
    ui.alertDetail.hidden = !result.detail;
    ui.alert.hidden = false;
  }

  function showResult(next) {
    state.result = next;
    renderResult();
    renderAlert();
  }

  function showError(code, detail) {
    showResult({
      kind: 'error',
      expression: state.result.expression,
      value: '',
      code: typeof code === 'string' && code !== '' ? code : 'UNKNOWN',
      detail: typeof detail === 'string' ? detail : ''
    });
  }

  /* Timeout state: the readout carries the message in EN and DE, the alert
   * stays hidden because nothing failed in the sense of a server error. */
  function showTimeout() {
    showResult({
      kind: 'timeout',
      expression: state.result.expression,
      value: '',
      code: 'TIMEOUT',
      detail: ''
    });
  }

  function setBusy(busy) {
    ui.submitLabel.textContent = dict(busy ? 'form.submitting' : 'form.submit');
    ui.submit.setAttribute('aria-disabled', busy ? 'true' : 'false');
    ui.submit.classList.toggle('is-busy', busy);
    ui.form.setAttribute('aria-busy', busy ? 'true' : 'false');
  }

  /* ---------- health ---------- */

  function renderHealth() {
    ui.health.setAttribute('data-state', state.health);
    ui.healthText.textContent = dict('health.' + state.health);
  }

  function setHealth(next) {
    if (state.health === next) {
      return;
    }
    state.health = next;
    renderHealth();
  }

  function checkHealth() {
    return request('GET', '/api/health').then(function (response) {
      var healthy = response.ok && response.body && response.body.status === 'ok';
      setHealth(healthy ? 'ok' : 'down');
    }, function () {
      setHealth('down');
    });
  }

  /* ---------- list of past calculations ---------- */

  function timeFormatter() {
    var locale = state.lang === 'de' ? 'de-DE' : 'en-GB';
    return new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' });
  }

  function dateTimeFormatter() {
    var locale = state.lang === 'de' ? 'de-DE' : 'en-GB';
    return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' });
  }

  function logItem(entry, shortTime, longTime) {
    var item = document.createElement('li');
    item.className = 'log__item';

    var expression = document.createElement('span');
    expression.className = 'log__expression';
    expression.textContent = formatExpression(entry.operator, entry.left, entry.right);

    var value = document.createElement('span');
    value.className = 'log__value';
    value.textContent = typeof entry.result === 'string' && entry.result !== '' ? entry.result : '\u2014';

    var stamp = document.createElement('time');
    stamp.className = 'log__time';
    var moment = new Date(entry.created_at);
    if (!isNaN(moment.getTime())) {
      stamp.setAttribute('datetime', moment.toISOString());
      stamp.textContent = shortTime.format(moment);
      stamp.setAttribute('title', longTime.format(moment));
    }

    item.appendChild(expression);
    item.appendChild(value);
    item.appendChild(stamp);
    return item;
  }

  function renderLog() {
    var i;
    while (ui.logList.firstChild) {
      ui.logList.removeChild(ui.logList.firstChild);
    }

    if (state.logState === 'loading' || state.logState === 'idle') {
      ui.logNote.textContent = dict('log.loading');
      ui.logNote.hidden = false;
      return;
    }
    if (state.logState === 'error') {
      ui.logNote.textContent = dict('log.error');
      ui.logNote.hidden = false;
      return;
    }

    ui.logNote.textContent = dict('log.empty');
    ui.logNote.hidden = state.logEntries.length > 0;

    if (state.logEntries.length === 0) {
      return;
    }

    var shortTime = timeFormatter();
    var longTime = dateTimeFormatter();
    var fragment = document.createDocumentFragment();
    for (i = 0; i < state.logEntries.length; i += 1) {
      fragment.appendChild(logItem(state.logEntries[i], shortTime, longTime));
    }
    ui.logList.appendChild(fragment);
  }

  function loadLog() {
    if (state.logState === 'idle') {
      state.logState = 'loading';
      renderLog();
    }
    return request('GET', '/api/history').then(function (response) {
      if (response.status === 401) {
        return;
      }
      if (!response.ok || !Array.isArray(response.body)) {
        state.logState = 'error';
        renderLog();
        return;
      }
      state.logEntries = response.body;
      state.logState = 'ready';
      renderLog();
    }, function () {
      state.logState = 'error';
      renderLog();
    });
  }

  /* ---------- HTTP ---------- */

  function request(method, path, body) {
    var init = { method: method, headers: { Accept: 'application/json' } };
    if (typeof body !== 'undefined') {
      init.headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(body);
    }
    if (typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function') {
      init.signal = AbortSignal.timeout(REQUEST_TIMEOUT_MS);
    }
    return fetch(path, init).then(function (response) {
      return response.text().then(function (text) {
        var payload = null;
        if (text) {
          try {
            payload = JSON.parse(text);
          } catch (error) {
            payload = null;
          }
        }
        return { ok: response.ok, status: response.status, body: payload };
      });
    }).then(function (response) {
      if (response.status === 401) {
        handleUnauthorized();
      }
      return response;
    });
  }

  function sleep(milliseconds) {
    return new Promise(function (resolve) {
      window.setTimeout(resolve, milliseconds);
    });
  }

  /* Maps every failed HTTP response onto a visible state. No branch leaves the
   * hint empty: 504 is the timeout state, OVERLOADED the busy hint, anything
   * else the server's code and detail or a generic fallback. */
  function showApiError(response) {
    if (response && response.status === 401) {
      return;
    }
    var body = response && response.body && typeof response.body === 'object' ? response.body : {};
    var code = typeof body.code === 'string' ? body.code : '';
    var detail = typeof body.detail === 'string' ? body.detail : '';

    if (response.status === 504 || code === 'TIMEOUT') {
      showTimeout();
      return;
    }
    if (code === 'OVERLOADED') {
      showError('OVERLOADED', detail);
      return;
    }
    if (code === '') {
      code = response.status === 503 ? 'UNAVAILABLE' : 'UNKNOWN';
    }
    showError(code, detail);
  }

  function waitForResult(id) {
    var deadline = Date.now() + POLL_DEADLINE_MS;
    var poll = function () {
      if (Date.now() >= deadline) {
        showTimeout();
        return Promise.resolve();
      }
      return sleep(POLL_INTERVAL_MS).then(function () {
        return request('GET', '/api/results/' + encodeURIComponent(id));
      }).then(function (response) {
        if (response.ok && response.body) {
          var status = response.body.status;
          if (status === 'done') {
            var exact = typeof response.body.result === 'string' ? response.body.result : '';
            showResult({
              kind: 'done',
              expression: state.result.expression,
              value: exact === '' ? '\u2014' : exact,
              code: '',
              detail: ''
            });
            return undefined;
          }
          if (status === 'timeout') {
            showTimeout();
            return undefined;
          }
          if (status === 'error') {
            var failure = response.body.error || {};
            showError(
              typeof failure.code === 'string' && failure.code !== '' ? failure.code : 'INTERNAL_ERROR',
              typeof failure.detail === 'string' ? failure.detail : ''
            );
            return undefined;
          }
          return poll();
        }
        showApiError(response);
        return undefined;
      }, function () {
        showError('NETWORK', '');
        return undefined;
      });
    };
    return poll();
  }

  function handleSubmit(event) {
    event.preventDefault();
    if (state.busy) {
      return;
    }

    var left = ui.left.value.trim();
    var right = ui.right.value.trim();
    var chosen = ui.form.querySelector('input[name="operator"]:checked');
    var operator = chosen ? chosen.value : '+';

    if (left === '' || right === '') {
      showError('INVALID_OPERAND', '');
      (left === '' ? ui.left : ui.right).focus();
      return;
    }

    state.busy = true;
    setBusy(true);
    showResult({
      kind: 'pending',
      expression: formatExpression(operator, left, right),
      value: '',
      code: '',
      detail: ''
    });

    request('POST', '/api/calculate', { operator: operator, left: left, right: right }).then(function (response) {
      if (response.status === 202 && response.body && typeof response.body.calculation_id === 'string') {
        return waitForResult(response.body.calculation_id);
      }
      showApiError(response);
      return undefined;
    }, function () {
      showError('NETWORK', '');
    }).then(function () {
      state.busy = false;
      setBusy(false);
      return loadLog();
    });
  }

  /* ---------- start ---------- */

  function init() {
    cacheUi();

    var stored = storedLanguage();
    state.lang = stored || 'en';

    applyStaticTranslations();
    renderLanguage();
    renderAccount();
    renderResult();
    renderAlert();
    renderLog();
    renderHealth();

    ui.form.addEventListener('submit', handleSubmit);
    ui.refresh.addEventListener('click', function () {
      loadLog();
    });
    ui.langButtons.forEach(function (button) {
      button.addEventListener('click', function () {
        setLanguage(button.getAttribute('data-lang'));
      });
    });

    loadSession();
    loadLog();
    checkHealth();
    window.setInterval(checkHealth, HEALTH_INTERVAL_MS);
    window.addEventListener('online', function () {
      checkHealth();
    });
    /* Coming back from the login redirect through the back/forward cache
        must not keep the signed-out view or another visitor's list. */
    window.addEventListener('pageshow', function (event) {
      if (event.persisted) {
        loadSession();
        loadLog();
      }
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
}());
