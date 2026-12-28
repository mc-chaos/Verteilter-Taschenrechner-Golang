#!/usr/bin/env bats
bats_require_minimum_version 1.5.0
# Tests für den Hook .githooks/hooks/pre-commit/090-main-commit-guard.
#
# Verhalten laut TASK-27: Direkte Commits auf `main` werden abgelehnt
# (Exit != 0, verständliche Fehlermeldung auf stderr). Merge-Commits aus
# `git merge` (erkennbar an .git/MERGE_HEAD) bleiben erlaubt, ebenso
# Commits auf allen anderen Branches.
#
# Der Hook wird direkt per absolutem Pfad in einem temporären Git-Repo
# ausgeführt, nicht über `git commit` (keine anderen Hooks, keine
# Identität nötig). Es gibt bewusst keinen initialen Commit: der Hook
# darf keine Historie brauchen (symbolic-ref reicht für den Branch).
#
# Alle Temporärpfade liegen unter <worktree>/tmp/ (gitignored); TMPDIR
# zeigt dorthin. Aufräumen in teardown per `find -depth -delete`
# (rm ist für diese Lane gesperrt).

setup() {
  WT_ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd -P)"
  HOOK="$WT_ROOT/.githooks/hooks/pre-commit/090-main-commit-guard"
  if [ ! -f "$HOOK" ]; then
    echo "Hook nicht gefunden (Red-Phase erwartet): $HOOK"
    return 1
  fi
  if [ ! -x "$HOOK" ]; then
    echo "Hook ist nicht ausführbar: $HOOK"
    return 1
  fi

  SCRATCH="$WT_ROOT/tmp/main-commit-guard-bats.$BATS_TEST_NUMBER"
  # Reste eines abgebrochenen früheren Laufs entfernen, damit Marker
  # nicht aus einem alten Lauf stammen können.
  if [ -d "$SCRATCH" ]; then
    find "$SCRATCH" -depth -delete
  fi
  TEST_REPO="$SCRATCH/repo"
  mkdir -p "$SCRATCH/tmpdir"
  export TMPDIR="$SCRATCH/tmpdir"

  # --template= unterdrückt globale Hook-Templates: keine echten Hooks
  # im Test-Repository.
  git init -q --template= "$TEST_REPO"
  git -C "$TEST_REPO" config user.email prover@example.invalid
  git -C "$TEST_REPO" config user.name Prover
  # Branch main ohne Commit: unborn HEAD reicht, der Hook prüft nur den
  # Branch-Namen und MERGE_HEAD, nicht die Historie.
  git -C "$TEST_REPO" symbolic-ref HEAD refs/heads/main
}

teardown() {
  if [ -n "${SCRATCH:-}" ] && [ -d "$SCRATCH" ]; then
    find "$SCRATCH" -depth -delete
  fi
}

@test "main ohne Merge: Hook lehnt ab (Exit != 0) mit Fehlermeldung auf stderr" {
  cd "$TEST_REPO"
  # --separate-stderr: bats hält stderr getrennt in $stderr; eine
  # Shell-Umleitung 2>datei landet sonst in der bats-Capture (leere Datei).
  run --separate-stderr "$HOOK" </dev/null

  [ "$status" -ne 0 ]
  # Die Meldung muss auf stderr stehen, nicht nur auf stdout.
  [ -n "$stderr" ]
  # Verständlich: die Meldung benennt den geschützten Branch.
  grep -q 'main' <<<"$stderr"
}

@test "Feature-Branch: Hook endet mit 0" {
  git -C "$TEST_REPO" checkout -q -b feature/test

  cd "$TEST_REPO"
  run "$HOOK" </dev/null

  [ "$status" -eq 0 ]
}

@test "main mit .git/MERGE_HEAD (Merge aus git merge): Hook endet mit 0" {
  # 40 Hex-Zeichen wie ein echter SHA-1; das Repo hat keine Historie,
  # der Hook darf den Inhalt nicht gegen die Objektdatenbank prüfen.
  printf '%040d\n' 0 >"$TEST_REPO/.git/MERGE_HEAD"

  cd "$TEST_REPO"
  run "$HOOK" </dev/null

  [ "$status" -eq 0 ]
}

@test "main mit MERGE_HEAD: nur Dateiexistenz zählt, Inhalt egal" {
  printf 'kein-gueltiger-sha\n' >"$TEST_REPO/.git/MERGE_HEAD"

  cd "$TEST_REPO"
  run "$HOOK" </dev/null

  [ "$status" -eq 0 ]
}