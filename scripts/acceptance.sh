#!/usr/bin/env bash
# Linting: shellcheck scripts/acceptance.sh
# Testing: bash -n scripts/acceptance.sh; scripts/acceptance.sh -h
# Runs the Robot acceptance suites against the podman-compose stack.

set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
cd "$repo_root"

usage() {
  cat <<'EOF'
Usage: scripts/acceptance.sh [options]

Starts the podman-compose stack, waits for the WebUI on the loopback port and
runs the Robot acceptance suites in tests/acceptance.

Options:
  --degraded          also run the degraded profiles (timeout, overload)
  --no-build          do not rebuild the service images
  --env-file <path>   environment file for podman-compose
                      (default: .tmp/smoke-env)
  -h, --help          show this help
EOF
}

degraded=false
build=true
env_file=".tmp/smoke-env"

while [ $# -gt 0 ]; do
  case "$1" in
  --degraded) degraded=true ;;
  --no-build) build=false ;;
  --env-file)
    if [ $# -lt 2 ]; then
      echo "acceptance: --env-file braucht einen Pfad" >&2
      exit 2
    fi
    env_file="$2"
    shift
    ;;
  --env-file=*) env_file="${1#*=}" ;;
  -h | --help)
    usage
    exit 0
    ;;
  *)
    echo "acceptance: unbekannte Option: $1" >&2
    usage >&2
    exit 2
    ;;
  esac
  shift
done

if [ ! -f "$env_file" ]; then
  echo "acceptance: Umgebungsdatei '$env_file' fehlt." >&2
  echo "acceptance: Vorlage config/env.example kopieren und Werte setzen." >&2
  exit 2
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "acceptance: curl wird fuer den Health-Wait benoetigt." >&2
  exit 2
fi

stamp="$(date +%Y%m%d-%H%M%S)"
logdir=".tmp/acceptance-$stamp"
mkdir -p "$logdir"
webui_url="${WEBUI_URL:-http://localhost:8080}"

first_failure=0
record_failure() {
  if [ "$first_failure" -eq 0 ]; then
    first_failure="$1"
  fi
}

compose() {
  podman-compose --env-file "$env_file" "$@"
}

# shellcheck disable=SC2317,SC2329  # invoked indirectly through the EXIT trap
cleanup() {
  local rc=$?
  echo "acceptance: Stack herunterfahren..."
  compose down >>"$logdir/down.log" 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT

start_stack() {
  if [ "$build" = true ]; then
    compose up -d --build
  else
    compose up -d
  fi
}

wait_for_webui() {
  local deadline=$((SECONDS + 180))
  while [ "$SECONDS" -lt "$deadline" ]; do
    if curl -fsS -o /dev/null "$webui_url/"; then
      echo "acceptance: WebUI erreichbar ($webui_url)"
      return 0
    fi
    sleep 2
  done
  echo "acceptance: WebUI nach 180 s nicht erreichbar" >&2
  return 1
}

# Sets KEY=VALUE in the environment file, replacing an existing line.
set_profile_var() {
  local assignment="$1"
  local key="${assignment%%=*}"
  local tmp="$env_file.tmp.$$"
  {
    grep -v "^${key}=" "$env_file" || true
    printf '%s\n' "$assignment"
  } >"$tmp"
  mv "$tmp" "$env_file"
}

# Loads KEY=VALUE lines of the environment file without evaluating shell code
# and without logging any value.
load_env_file() {
  local line key value
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
    "" | '#'*) continue ;;
    esac
    key="${line%%=*}"
    value="${line#*=}"
    case "$key" in
    *[!A-Za-z0-9_]*) continue ;;
    esac
    export "$key=$value"
  done <"$env_file"
}

# Runs Robot in a subshell with the environment file exported, so the suites
# see HISTORY_KEEP, HISTORY_INTERVAL and the degraded profile values.
run_robot() {
  local log_file="$1"
  shift
  (
    load_env_file
    uv run --project config/robot robot "$@"
  ) >"$log_file" 2>&1
}

# Runs one degraded profile with its own stack restart, then restores the
# environment file. A failure is recorded but does not stop the other runs.
run_degraded() {
  local name="$1"
  shift
  local backup="$logdir/env-file-$name.bak"
  local assignments=("$@")

  cp "$env_file" "$backup"
  local assignment
  for assignment in "${assignments[@]}"; do
    set_profile_var "$assignment"
  done

  echo "acceptance: Degraded-Profil '$name' vorbereiten..."
  compose down >>"$logdir/degraded-$name-down.log" 2>&1 || true

  local rc=0
  if start_stack >"$logdir/degraded-$name-up.log" 2>&1 &&
    wait_for_webui >>"$logdir/degraded-$name-up.log" 2>&1; then
    if run_robot "$logdir/degraded-$name-robot.log" \
      -d "$logdir/robot-$name" --include degraded \
      tests/acceptance; then
      echo "acceptance: Degraded-Profil '$name' gruen"
    else
      rc=$?
      echo "acceptance: Degraded-Profil '$name' rot (Exit $rc)" >&2
      record_failure "$rc"
    fi
  else
    rc=$?
    echo "acceptance: Degraded-Profil '$name' Start fehlgeschlagen (Exit $rc)" >&2
    record_failure "$rc"
  fi

  cp "$backup" "$env_file"
}

echo "acceptance: Logs unter $logdir"

rc=0
if start_stack >"$logdir/up.log" 2>&1 &&
  wait_for_webui >"$logdir/health.log" 2>&1; then
  if run_robot "$logdir/robot.log" \
    -d "$logdir/robot" tests/acceptance; then
    echo "acceptance: Hauptlauf gruen"
  else
    rc=$?
    echo "acceptance: Hauptlauf rot (Exit $rc)" >&2
    record_failure "$rc"
  fi
else
  rc=$?
  echo "acceptance: Stack oder Health-Wait fehlgeschlagen (Exit $rc)" >&2
  record_failure "$rc"
fi

if [ "$degraded" = true ]; then
  run_degraded timeout RESULT_WAIT=0s FRONTEND_RESULT_STREAM=no-results
  run_degraded overload BACKEND_MAX_CONCURRENT=0
fi

if [ "$first_failure" -ne 0 ]; then
  echo "acceptance: FEHLGESCHLAGEN (erster Exit $first_failure)" >&2
  exit "$first_failure"
fi

echo "acceptance: alle Laeufe gruen (Logs: $logdir)"
exit 0
