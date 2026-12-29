#!/usr/bin/env bats
bats_require_minimum_version 1.5.0
# Tests for the native permission list in opencode.jsonc (TASK-38, Council Q46).
#
# Q46 (TASK-37, 6/6 yes) grants warden exactly four additional rules:
# edit/write allow on webui/** and worktrees/**/webui/**. No apply_patch,
# no other agent, no other rule. These tests pin that decision against
# agents.warden.permissions in the checkout under test (worktree root).
#
# The config is JSONC: a small state machine strips // and /* */ comments
# outside strings, then python3 json.loads parses the result. Every check
# prints OK on success; the tests assert both exit 0 and the OK marker so
# a check that never ran cannot pass silently. Negative checks guard
# against vacuity (non-empty permission list, other agents present).
#
# Scratch paths live under <worktree>/tmp/ (gitignored); cleanup in
# teardown uses `find -depth -delete` (rm is locked for this lane).

setup() {
  WT_ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd -P)"
  CONFIG="$WT_ROOT/opencode.jsonc"
  if [ ! -f "$CONFIG" ]; then
    fail "opencode.jsonc not found: $CONFIG"
  fi
  if ! command -v python3 >/dev/null 2>&1; then
    fail "python3 is required for JSONC parsing"
  fi

  SCRATCH="$WT_ROOT/tmp/opencode-permissions-bats.$BATS_TEST_NUMBER"
  # Remove leftovers of an aborted earlier run so results cannot come
  # from a stale helper.
  if [ -d "$SCRATCH" ]; then
    find "$SCRATCH" -depth -delete
  fi
  mkdir -p "$SCRATCH"
  CHECK_PY="$SCRATCH/check.py"

  cat >"$CHECK_PY" <<'PY'
import json
import sys


def strip_jsonc(text):
    """Remove // and /* */ comments outside JSON strings."""
    out = []
    i = 0
    n = len(text)
    state = "code"
    while i < n:
        c = text[i]
        if state == "code":
            if c == '"':
                out.append(c)
                state = "str"
                i += 1
            elif c == "/" and i + 1 < n and text[i + 1] == "/":
                state = "line"
                i += 2
            elif c == "/" and i + 1 < n and text[i + 1] == "*":
                state = "block"
                i += 2
            else:
                out.append(c)
                i += 1
        elif state == "str":
            out.append(c)
            if c == "\\" and i + 1 < n:
                out.append(text[i + 1])
                i += 2
            elif c == '"':
                state = "code"
                i += 1
            else:
                i += 1
        elif state == "line":
            if c == "\n":
                out.append(c)
                state = "code"
            i += 1
        else:  # block comment; keep newlines so line numbers stay usable
            if c == "*" and i + 1 < n and text[i + 1] == "/":
                state = "code"
                i += 2
            else:
                if c == "\n":
                    out.append(c)
                i += 1
    return "".join(out)


def fail(msg):
    print(msg, file=sys.stderr)
    sys.exit(1)


check, path = sys.argv[1], sys.argv[2]
try:
    with open(path, encoding="utf-8") as fh:
        data = json.loads(strip_jsonc(fh.read()))
except Exception as exc:  # noqa: BLE001 - report any parse failure
    fail(f"opencode.jsonc is not valid JSONC: {exc}")

agents = data.get("agents")
if not isinstance(agents, dict):
    fail("agents is not an object")
warden = agents.get("warden")
if not isinstance(warden, dict):
    fail("agents.warden is missing")
perms = warden.get("permissions")
if not isinstance(perms, list) or not perms:
    fail("agents.warden.permissions is not a non-empty list")

WEBUI = {"webui/**", "worktrees/**/webui/**"}
NEW_RULES = [
    {"action": "edit", "resource": "webui/**", "effect": "allow"},
    {"action": "edit", "resource": "worktrees/**/webui/**", "effect": "allow"},
    {"action": "write", "resource": "webui/**", "effect": "allow"},
    {"action": "write", "resource": "worktrees/**/webui/**", "effect": "allow"},
]


def key(rule):
    return json.dumps(rule, sort_keys=True)


if check == "valid":
    pass  # parsing plus the guards above already proved the property
elif check.startswith("rule:"):
    _, action, resource = check.split(":", 2)
    want = {"action": action, "resource": resource, "effect": "allow"}
    if want not in perms:
        fail(f"warden.permissions is missing rule {key(want)}")
elif check == "webui-set":
    got = [r for r in perms if isinstance(r, dict) and r.get("resource") in WEBUI]
    if sorted(map(key, got)) != sorted(map(key, NEW_RULES)):
        fail(
            "warden webui rules are not exactly the four Q46 rules: "
            f"expected {sorted(map(key, NEW_RULES))}, got {sorted(map(key, got))}"
        )
elif check == "no-apply-patch":
    bad = [
        r
        for r in perms
        if isinstance(r, dict)
        and r.get("action") == "apply_patch"
        and r.get("resource") in WEBUI
    ]
    if bad:
        fail(f"warden has apply_patch rules on webui: {bad}")
elif check == "no-other-agent":
    others = [name for name in agents if name != "warden"]
    if not others:
        fail("no other agents present; this check would be vacuous")
    for name in others:
        agent = agents[name]
        plist = agent.get("permissions") if isinstance(agent, dict) else None
        if not isinstance(plist, list):
            fail(f"agents.{name}.permissions is not a list")
        for r in plist:
            if (
                isinstance(r, dict)
                and r.get("action") in ("edit", "write")
                and r.get("effect") == "allow"
                and r.get("resource") in WEBUI
            ):
                fail(
                    f"agents.{name} has {r.get('action')} allow on "
                    f"{r.get('resource')}; only warden may hold webui allows"
                )
elif check == "legacy":
    for action, resource in (
        ("edit", "opencode.jsonc"),
        ("write", "opencode.jsonc"),
        ("edit", "scripts/**"),
        ("write", "scripts/**"),
    ):
        want = {"action": action, "resource": resource, "effect": "allow"}
        if want not in perms:
            fail(f"warden.permissions lost existing rule {key(want)}")
else:
    fail(f"unknown check: {check}")

print("OK")
PY
}

teardown() {
  if [ -n "${SCRATCH:-}" ] && [ -d "$SCRATCH" ]; then
    find "$SCRATCH" -depth -delete
  fi
}

@test "opencode.jsonc is valid JSONC and agents.warden.permissions is a non-empty list" {
  run python3 "$CHECK_PY" valid "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden has edit allow on webui/** (Q46)" {
  run python3 "$CHECK_PY" "rule:edit:webui/**" "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden has edit allow on worktrees/**/webui/** (Q46)" {
  run python3 "$CHECK_PY" "rule:edit:worktrees/**/webui/**" "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden has write allow on webui/** (Q46)" {
  run python3 "$CHECK_PY" "rule:write:webui/**" "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden has write allow on worktrees/**/webui/** (Q46)" {
  run python3 "$CHECK_PY" "rule:write:worktrees/**/webui/**" "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden webui rules are exactly the four Q46 rules (no duplicates, no extras)" {
  run python3 "$CHECK_PY" webui-set "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden has no apply_patch rule on webui/** or worktrees/**/webui/**" {
  run python3 "$CHECK_PY" no-apply-patch "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "no other agent has edit/write allow on webui/** or worktrees/**/webui/**" {
  run python3 "$CHECK_PY" no-other-agent "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}

@test "warden keeps existing edit/write allows for opencode.jsonc and scripts/**" {
  run python3 "$CHECK_PY" legacy "$CONFIG"
  [ "$status" -eq 0 ]
  [ "$output" = "OK" ]
}