// TASK-34.11 AC#1 — static assets, bilingual structure, language persistence.
// The pinned interface and DOM contract live in ./contract.mjs (read it
// first). These tests are browser-independent: Node builtins only, fake
// DOM/fetch/storage from the contract helper. RED until webui/ exists.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import * as app from '../../../webui/app.js';
import {
  REQUIRED_KEYS, REQUIRED_IDS, LANGUAGE_STORAGE_KEY,
  makeStorage, makeDocument, makeFetch, makeResponse, makeSleep, fire,
  settle, webuiDirUrl,
} from './contract.mjs';

function readAsset(name) {
  const path = fileURLToPath(new URL(name, webuiDirUrl));
  assert.ok(existsSync(path), `required asset missing: webui/${name}`);
  const text = readFileSync(path, 'utf8');
  assert.ok(text.trim().length > 0, `webui/${name} must not be empty`);
  return text;
}

test('AC1: webui/index.html, styles.css and app.js exist and are non-empty', () => {
  readAsset('index.html');
  readAsset('styles.css');
  readAsset('app.js');
});

test('AC1: index.html is self-contained (no CDN/framework references)', () => {
  const html = readAsset('index.html');
  assert.doesNotMatch(
    html,
    /(?:src|href)\s*=\s*["'](?:https?:)?\/\//i,
    'index.html must not reference external origins (CDN/framework)',
  );
  assert.match(html, /styles\.css/, 'index.html must link styles.css');
  assert.match(
    html,
    /<script[^>]*type\s*=\s*["']module["'][^>]*src\s*=\s*["'](?:\.\/)?app\.js["']|<script[^>]*src\s*=\s*["'](?:\.\/)?app\.js["'][^>]*type\s*=\s*["']module["']/,
    'index.html must load app.js as an ES module',
  );
});

test('AC1: styles.css and app.js are self-contained', () => {
  const css = readAsset('styles.css');
  assert.doesNotMatch(css, /@import/i, 'styles.css must not @import');
  assert.doesNotMatch(
    css,
    /url\(\s*['"]?(?:https?:)?\/\//i,
    'styles.css must not load external resources',
  );
  const js = readAsset('app.js');
  assert.doesNotMatch(js, /https?:\/\//, 'app.js must not contain external URLs');
});

test('AC1: index.html has English default, project name and all pinned ids', () => {
  const html = readAsset('index.html');
  assert.match(html, /<html[^>]*\blang\s*=\s*["']en["']/, 'html lang must be en');
  assert.ok(
    html.includes('Verteilter Taschenrechner'),
    'project name must appear verbatim in the header',
  );
  for (const id of REQUIRED_IDS) {
    assert.ok(
      new RegExp(`\\bid\\s*=\\s*["']${id}["']`).test(html),
      `index.html must contain element id="${id}"`,
    );
  }
  const toggle = html.match(/<button[^>]*\bid\s*=\s*["']lang-toggle["'][^>]*>([\s\S]*?)<\/button>/);
  assert.ok(toggle, 'lang-toggle must be a <button>');
  assert.ok(
    toggle[1].replace(/<[^>]*>/g, '').trim().length > 0,
    'lang-toggle must have a visible static label',
  );
});

test('AC1: translation table covers every required key in EN and DE', () => {
  assert.ok(app.translations && app.translations.en && app.translations.de);
  const enKeys = Object.keys(app.translations.en).sort();
  const deKeys = Object.keys(app.translations.de).sort();
  assert.deepEqual(deKeys, enKeys, 'EN and DE key sets must be identical');
  for (const key of REQUIRED_KEYS) {
    assert.ok(enKeys.includes(key), `missing translation key: ${key}`);
  }
  for (const key of enKeys) {
    for (const lang of ['en', 'de']) {
      const value = app.translations[lang][key];
      assert.equal(typeof value, 'string', `${lang}.${key} must be a string`);
      assert.ok(value.trim().length > 0, `${lang}.${key} must not be empty`);
    }
  }
});

test('AC1: project name is exact and no other string is copied untranslated', () => {
  assert.equal(app.translations.en.projectName, 'Verteilter Taschenrechner');
  assert.equal(app.translations.de.projectName, 'Verteilter Taschenrechner');
  // Identical cognates are allowed only for the project name and 'operator'
  // (the word is spelled the same in EN and DE). Every other key must have
  // a genuinely different German string (NFR-009).
  const sameAllowed = new Set(['projectName', 'operator']);
  for (const key of Object.keys(app.translations.en)) {
    if (sameAllowed.has(key)) continue;
    assert.notEqual(
      app.translations.en[key],
      app.translations.de[key],
      `${key} must differ between EN and DE (NFR-009)`,
    );
  }
});

test('AC1: t() resolves keys and throws for unknown language or key', () => {
  assert.equal(app.t('en', 'calculate'), app.translations.en.calculate);
  assert.equal(app.t('de', 'calculate'), app.translations.de.calculate);
  assert.throws(() => app.t('en', 'no-such-key'), Error);
  assert.throws(() => app.t('fr', 'calculate'), Error);
});

test('AC1: exported constants pin the storage key and polling contract', () => {
  assert.equal(app.LANGUAGE_STORAGE_KEY, LANGUAGE_STORAGE_KEY);
  assert.equal(app.POLL_INTERVAL_MS, 500);
  assert.equal(app.POLL_TIMEOUT_MS, 5000);
  assert.equal(app.TRACE_HEADER, 'X-Trace-Id');
});

test('AC1: loadLanguage defaults to English and saveLanguage persists', () => {
  assert.equal(app.loadLanguage(makeStorage()), 'en');
  assert.equal(app.loadLanguage(makeStorage({ [LANGUAGE_STORAGE_KEY]: 'de' })), 'de');
  assert.equal(app.loadLanguage(makeStorage({ [LANGUAGE_STORAGE_KEY]: 'fr' })), 'en');
  assert.equal(app.loadLanguage(makeStorage({ [LANGUAGE_STORAGE_KEY]: '' })), 'en');
  const storage = makeStorage();
  app.saveLanguage(storage, 'de');
  assert.equal(storage.getItem(LANGUAGE_STORAGE_KEY), 'de');
});

// Shared env for init-based language tests: session 401 keeps the gate up,
// so no calculator/history traffic interferes with the language assertions.
function makeGateEnv(storage) {
  const document = makeDocument();
  const fetch = makeFetch(() => makeResponse(401, { detail: 'no session', code: 'UNAUTHORIZED' }));
  return { document, fetch, storage, sleep: makeSleep() };
}

test('AC1: init renders English by default with a visible German toggle', async () => {
  const env = makeGateEnv(makeStorage());
  const handle = await app.init(env);
  await settle();
  const el = env.document.elements;
  assert.equal(handle.language, 'en');
  assert.equal(el['project-name'].textContent, 'Verteilter Taschenrechner');
  assert.equal(el['calculate-button'].textContent, app.translations.en.calculate);
  assert.equal(el['label-left'].textContent, app.translations.en.leftOperand);
  assert.equal(el['label-right'].textContent, app.translations.en.rightOperand);
  assert.equal(el['label-operator'].textContent, app.translations.en.operator);
  assert.equal(el['history-title'].textContent, app.translations.en.history);
  assert.equal(el['admin-history-title'].textContent, app.translations.en.adminHistory);
  assert.equal(el['login-gate-message'].textContent, app.translations.en.loginGateMessage);
  assert.equal(el['login-link'].textContent, app.translations.en.signIn);
  assert.equal(el['lang-toggle'].textContent, app.translations.en.switchToGerman);
  assert.equal(el['operand-left'].getAttribute('placeholder'), app.translations.en.leftPlaceholder);
  assert.equal(el['operand-right'].getAttribute('placeholder'), app.translations.en.rightPlaceholder);
});

test('AC1: toggle switches every visible string to German and persists', async () => {
  const storage = makeStorage();
  const env = makeGateEnv(storage);
  const handle = await app.init(env);
  await settle();
  fire(env.document.elements['lang-toggle'], 'click');
  await settle();
  const el = env.document.elements;
  assert.equal(handle.language, 'de');
  assert.equal(storage.getItem(LANGUAGE_STORAGE_KEY), 'de');
  assert.equal(el['calculate-button'].textContent, app.translations.de.calculate);
  assert.equal(el['label-left'].textContent, app.translations.de.leftOperand);
  assert.equal(el['label-right'].textContent, app.translations.de.rightOperand);
  assert.equal(el['label-operator'].textContent, app.translations.de.operator);
  assert.equal(el['history-title'].textContent, app.translations.de.history);
  assert.equal(el['admin-history-title'].textContent, app.translations.de.adminHistory);
  assert.equal(el['login-gate-message'].textContent, app.translations.de.loginGateMessage);
  assert.equal(el['login-link'].textContent, app.translations.de.signIn);
  assert.equal(el['lang-toggle'].textContent, app.translations.de.switchToEnglish);
  assert.equal(el['operand-left'].getAttribute('placeholder'), app.translations.de.leftPlaceholder);
  assert.equal(el['operand-right'].getAttribute('placeholder'), app.translations.de.rightPlaceholder);
  assert.equal(el['project-name'].textContent, 'Verteilter Taschenrechner');
});

test('AC1: language choice survives a reload (fresh init, same storage)', async () => {
  const storage = makeStorage();
  const first = makeGateEnv(storage);
  await app.init(first);
  await settle();
  fire(first.document.elements['lang-toggle'], 'click');
  await settle();
  assert.equal(storage.getItem(LANGUAGE_STORAGE_KEY), 'de');

  // Reload simulation: a brand-new DOM/env, only the storage survives.
  const second = makeGateEnv(storage);
  const handle = await app.init(second);
  await settle();
  assert.equal(handle.language, 'de');
  assert.equal(second.document.elements['calculate-button'].textContent, app.translations.de.calculate);
  assert.equal(second.document.elements['lang-toggle'].textContent, app.translations.de.switchToEnglish);
});
