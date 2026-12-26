#!/usr/bin/env bash
# Abnahme: vollstaendiger OIDC-PKCE-Login gegen Rauthy.
#
# Spielt den Browser-Flow nach:
#   1. Authorization-GET (Login-Seite, Cookies, CSRF-Token)
#   2. Proof-of-Work (Challenge holen, ueber Rauthys WASM mit node loesen)
#   3. Login (E-Mail/Passwort + PoW)
#   4. Code-Tausch (authorization_code + PKCE-Verifier)
#   5. Pruefung von Access- und ID-Token
#
# Es werden keine Token, Passwoerter oder Cookies ausgegeben.
# Benoetigt: laufender Stack mit Rauthy, curl, jq, node, openssl, base64.
#
# Pflicht-Variablen: RAUTHY_BASE_URL, RAUTHY_ADMIN_PASSWORD
# Optional: AUTH_USER, RAUTHY_HOST_HEADER, OIDC_CLIENT_ID,
#           OIDC_REDIRECT_URI, OIDC_WORK_DIR
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "$SCRIPT_DIR/../../.." && pwd)"
WORK_DIR="${OIDC_WORK_DIR:-$ROOT_DIR/.tmp/oidc-pkce-login}"

die() {
  printf 'FEHLER: %s\n' "$*" >&2
  exit 1
}

: "${RAUTHY_BASE_URL:?RAUTHY_BASE_URL ist nicht gesetzt (z. B. http://localhost:8080)}"
: "${RAUTHY_ADMIN_PASSWORD:?RAUTHY_ADMIN_PASSWORD ist nicht gesetzt (Admin-Passwort der Rauthy-Instanz)}"

AUTH_USER="${AUTH_USER:-admin@localhost}"
CLIENT_ID="${OIDC_CLIENT_ID:-calc-webui}"
REDIRECT_URI="${OIDC_REDIRECT_URI:-https://localhost:8080/auth/callback}"
SCOPE="openid profile email"
BASE="${RAUTHY_BASE_URL%/}"
HOST_HEADER="${RAUTHY_HOST_HEADER:-}"

for cmd in curl jq node openssl base64 sed awk; do
  command -v "$cmd" >/dev/null 2>&1 || die "benoetigtes Werkzeug fehlt: $cmd"
done
[ -f "$SCRIPT_DIR/solve_pow.mjs" ] || die "solve_pow.mjs fehlt neben diesem Skript"

mkdir -p "$WORK_DIR"
COOKIE_JAR="$WORK_DIR/cookies.txt"
: >"$COOKIE_JAR"

urlenc() { jq -rn --arg v "$1" '$v | @uri'; }

decode_jwt_payload() {
  local part="$1"
  part="${part//-/+}"
  part="${part//_//}"
  case $((${#part} % 4)) in
  2) part+="==" ;;
  3) part+="=" ;;
  esac
  printf '%s' "$part" | base64 -d
}

# --- PKCE-Werte erzeugen ---------------------------------------------------
verifier="$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=\n')"
challenge="$(printf '%s' "$verifier" | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '=')"
state="$(openssl rand -hex 16)"
nonce="$(openssl rand -hex 16)"

authorize_url="$BASE/auth/v1/oidc/authorize?response_type=code"
authorize_url+="&client_id=$(urlenc "$CLIENT_ID")"
authorize_url+="&redirect_uri=$(urlenc "$REDIRECT_URI")"
authorize_url+="&scope=$(urlenc "$SCOPE")"
authorize_url+="&state=$(urlenc "$state")"
authorize_url+="&nonce=$(urlenc "$nonce")"
authorize_url+="&code_challenge=$(urlenc "$challenge")"
authorize_url+="&code_challenge_method=S256"

curl_common=(--silent --show-error --cookie "$COOKIE_JAR" --cookie-jar "$COOKIE_JAR")
host_args=()
if [ -n "$HOST_HEADER" ]; then
  host_args=(-H "Host: $HOST_HEADER")
fi

# --- 1. Authorization-GET -------------------------------------------------
printf '== 1/5 Authorization-GET\n'
auth_html="$WORK_DIR/authorize.html"
auth_status="$(curl "${curl_common[@]}" "${host_args[@]}" -o "$auth_html" -w '%{http_code}' "$authorize_url")"
[ "$auth_status" = "200" ] || die "Authorization-GET lieferte HTTP $auth_status (erwartet 200)"
csrf="$(sed -n 's/.*id="tpl_csrf_token">\([^<]*\)<.*/\1/p' "$auth_html" | head -n1)"
[ -n "$csrf" ] || die "CSRF-Token nicht in der Login-Seite gefunden"

# --- 2. Proof-of-Work -----------------------------------------------------
printf '== 2/5 Proof-of-Work\n'
pow_resp="$(curl "${curl_common[@]}" "${host_args[@]}" -X POST -H 'Content-Type: application/json' -d '{}' "$BASE/auth/v1/pow")"
if pow_challenge="$(printf '%s' "$pow_resp" | jq -er 'if type == "string" then . else (.challenge // .pow // empty) end' 2>/dev/null)"; then
  :
else
  pow_challenge="$pow_resp"
fi
[ -n "$pow_challenge" ] || die "PoW-Challenge konnte nicht gelesen werden: $pow_resp"
pow_solution="$(node "$SCRIPT_DIR/solve_pow.mjs" "$pow_challenge")" || die "PoW konnte nicht geloest werden"

# --- 3. Login -------------------------------------------------------------
printf '== 3/5 Login\n'
payload="$(jq -n \
  --arg email "$AUTH_USER" \
  --arg pow "$pow_solution" \
  --arg client "$CLIENT_ID" \
  --arg redirect "$REDIRECT_URI" \
  --arg state "$state" \
  --arg nonce "$nonce" \
  --arg challenge "$challenge" \
  --arg password "$RAUTHY_ADMIN_PASSWORD" \
  '{email: $email, pow: $pow, client_id: $client, redirect_uri: $redirect,
    state: $state, nonce: $nonce, scopes: ["openid", "profile", "email"],
    code_challenge: $challenge, code_challenge_method: "S256",
    password: $password}')"

login_headers="$WORK_DIR/login.headers"
login_body="$WORK_DIR/login.json"
login_status="$(curl "${curl_common[@]}" "${host_args[@]}" \
  -D "$login_headers" -o "$login_body" -w '%{http_code}' \
  -H 'Content-Type: application/json' -H 'Accept: application/json' \
  -H "x-csrf-token: $csrf" \
  -d "$payload" "$BASE/auth/v1/oidc/authorize")"
case "$login_status" in
200 | 201 | 202 | 204 | 302 | 303 | 307 | 308) ;;
*) die "Login lieferte HTTP $login_status: $(head -c 300 "$login_body")" ;;
esac

location="$(awk 'BEGIN { IGNORECASE = 1 } /^location:/ { sub(/^[^:]*:[[:space:]]*/, ""); sub(/\r$/, ""); print; exit }' "$login_headers")"
if [ -z "$location" ]; then
  location="$(jq -r '.loc // .location // empty' "$login_body" 2>/dev/null || true)"
fi
code="$(printf '%s' "$location" | sed -n 's/.*[?&]code=\([^&]*\).*/\1/p')"

if [ -z "$code" ]; then
  # Fallback: mit der Login-Session erneut den Authorization-Endpunkt
  # aufrufen und den Redirect auswerten.
  follow_headers="$WORK_DIR/follow.headers"
  curl "${curl_common[@]}" "${host_args[@]}" -D "$follow_headers" -o /dev/null "$authorize_url"
  location="$(awk 'BEGIN { IGNORECASE = 1 } /^location:/ { sub(/^[^:]*:[[:space:]]*/, ""); sub(/\r$/, ""); print; exit }' "$follow_headers")"
  code="$(printf '%s' "$location" | sed -n 's/.*[?&]code=\([^&]*\).*/\1/p')"
fi
[ -n "$code" ] || die "Kein Authorization-Code erhalten (Location: ${location:-<leer>})"

# --- 4. Code-Tausch -------------------------------------------------------
printf '== 4/5 Code-Tausch\n'
token_resp_file="$WORK_DIR/token-response.json"
token_status="$(curl "${curl_common[@]}" "${host_args[@]}" \
  -o "$token_resp_file" -w '%{http_code}' \
  -H 'Content-Type: application/x-www-form-urlencoded' -H 'Accept: application/json' \
  --data-urlencode 'grant_type=authorization_code' \
  --data-urlencode "code=$code" \
  --data-urlencode "redirect_uri=$REDIRECT_URI" \
  --data-urlencode "client_id=$CLIENT_ID" \
  --data-urlencode "code_verifier=$verifier" \
  "$BASE/auth/v1/oidc/token")"
[ "$token_status" = "200" ] || die "Token-Endpunkt lieferte HTTP $token_status: $(head -c 300 "$token_resp_file")"

# --- 5. Token pruefen -----------------------------------------------------
printf '== 5/5 Token\n'
access_token="$(jq -er '.access_token' "$token_resp_file")" || die "access_token fehlt in der Token-Antwort"
id_token="$(jq -er '.id_token' "$token_resp_file")" || die "id_token fehlt in der Token-Antwort"
access_typ="$(decode_jwt_payload "$(printf '%s' "$access_token" | cut -d. -f2)" | jq -r '.typ // "unbekannt"')"
id_typ="$(decode_jwt_payload "$(printf '%s' "$id_token" | cut -d. -f2)" | jq -r '.typ // "unbekannt"')"
token_type="$(jq -r '.token_type // "unbekannt"' "$token_resp_file")"
scope_out="$(jq -r '.scope // "unbekannt"' "$token_resp_file")"

printf 'OK: token_type=%s access_token.typ=%s id_token.typ=%s scope=%s\n' \
  "$token_type" "$access_typ" "$id_typ" "$scope_out"
printf 'Artefakte: %s\n' "$WORK_DIR"
