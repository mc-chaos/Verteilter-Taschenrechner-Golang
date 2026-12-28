#!/bin/bash
# Linting: shellcheck scripts/backlog.sh
# Testing: bash -n scripts/backlog.sh; manuell
# Frameworks: git, backlog
#
# Wrapper fuer die backlog-CLI: fuehrt sie immer im Haupt-Checkout (Git-Wurzel)
# aus, damit in Worktrees nicht versehentlich ein eigenes backlog/ getroffen
# wird. Argumente werden unveraendert durchgereicht. Git-Umgebungsvariablen
# aus Hooks (z. B. GIT_DIR) werden bereinigt, damit die CLI den Haupt-Checkout
# erkennt und nicht den Worktree.

set -euo pipefail

if ! git rev-parse --git-dir >/dev/null 2>&1; then
  echo "backlog.sh: kein Git-Repository gefunden." >&2
  exit 1
fi

common_dir="$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)" || {
  echo "backlog.sh: Git-Wurzel konnte nicht ermittelt werden." >&2
  exit 1
}
root="$(dirname "$common_dir")"

# Git-Hook-Umgebung bereinigen, damit die CLI das Repo am CWD erkennt.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR \
  GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_PREFIX

current_root="$(pwd -P)"
if [ "$current_root" != "$root" ]; then
  echo "Hinweis: backlog läuft im Haupt-Checkout: $root" >&2
fi

cd "$root"
exec backlog "$@"
