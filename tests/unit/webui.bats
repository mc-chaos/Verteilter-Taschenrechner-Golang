#!/usr/bin/env bats
# TASK-34.11 — RED tests for the bilingual WebUI static assets (webui/).
#
# The pinned JS interface, DOM contract and trace header contract are
# documented in tests/unit/webui/contract.mjs; warden implements
# webui/index.html, webui/styles.css and webui/app.js against it without
# changing these tests. The Node suites use only Node builtins (node:test,
# node:assert, node:fs) with fake DOM/fetch/storage/sleep — no browser, no
# external services, no new dependencies. Node >= 22.7 is required (ESM
# syntax detection for webui/app.js without a package.json).
#
# Run: bats tests/unit/webui.bats   (or: node --test tests/unit/webui/)

setup() {
  WT_ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd -P)"
  if ! command -v node >/dev/null 2>&1; then
    fail "node not found on PATH"
  fi
}

run_suite() {
  local suite="$1"
  run node --test "$WT_ROOT/tests/unit/webui/$suite"
  if [ "$status" -ne 0 ]; then
    printf '%s\n' "$output" | tail -n 40 >&2
  fi
  [ "$status" -eq 0 ]
}

@test "AC1: webui assets are self-contained, bilingual and persist the language" {
  run_suite assets-i18n.test.mjs
}

@test "AC2: calculation polling, exact 5s timeout and localized error states" {
  run_suite calculation.test.mjs
}

@test "AC3: login gate, per-user/admin history and trace-id adoption" {
  run_suite session-trace.test.mjs
}
