# OIDC-PKCE-Abnahme (manuell)

## Zweck

`oidc-pkce-login.sh` spielt den vollständigen OIDC-Authorization-Code-Flow mit
PKCE gegen Rauthy durch, so wie ihn die WebUI nutzt:

1. Authorization-GET: Login-Seite, Session-Cookies und CSRF-Token holen.
2. Proof-of-Work: Challenge von Rauthy holen und mit dem Original-WASM
   (eingebettet in `solve_pow.mjs`) über `node` lösen.
3. Login: E-Mail, Passwort und PoW an den Authorization-Endpunkt senden.
4. Code-Tausch: Authorization-Code mit dem PKCE-Verifier gegen Access- und
   ID-Token tauschen.
5. Prüfen: Access-Token und ID-Token vorhanden, Typen ausgeben.

Das Skript gibt **keine** Token, Passwörter oder Cookies aus.

## Voraussetzungen

- Der Stack läuft (`podman-compose up -d`), Rauthy ist erreichbar.
- Ein Rauthy-Admin-Konto existiert.
- Werkzeuge: `bash`, `curl`, `jq`, `node`, `openssl`, `base64`, `sed`, `awk`.

## Umgebungsvariablen

| Variable | Pflicht | Bedeutung |
| --- | --- | --- |
| `RAUTHY_BASE_URL` | ja | Erreichbare Rauthy-Basis, z. B. `http://localhost:8080` |
| `RAUTHY_ADMIN_PASSWORD` | ja | Passwort des Admin-Kontos |
| `AUTH_USER` | nein | Login-E-Mail, Default `admin@localhost` |
| `RAUTHY_HOST_HEADER` | nein | `Host`-Header, falls Rauthy `localhost:8080` erwartet |
| `OIDC_CLIENT_ID` | nein | Client-ID, Default `calc-webui` |
| `OIDC_REDIRECT_URI` | nein | Redirect-URI, Default `https://localhost:8080/auth/callback` |
| `OIDC_WORK_DIR` | nein | Ablage für Cookies/Logs, Default `.tmp/oidc-pkce-login` |

`RAUTHY_BASE_URL` muss von dem Rechner aus erreichbar sein, auf dem das Skript
läuft. Läuft Rauthy nur im Podman-Netz, vorher einen erreichbaren Zugang
einrichten und die URL entsprechend setzen.

## Aufrufbeispiel

```bash
export RAUTHY_BASE_URL='http://localhost:8080'
export RAUTHY_ADMIN_PASSWORD='…'   # nie committen
# optional: export AUTH_USER='admin@localhost'

tests/acceptance/auth/oidc-pkce-login.sh
```

## Erwartete Ausgabe

Bei Erfolg endet das Skript mit Exit 0 und einer Zeile wie:

```text
OK: token_type=Bearer access_token.typ=Bearer id_token.typ=Id scope=openid profile email
```

`access_token.typ` und `id_token.typ` stammen aus der Nutzlast der JWTs,
`token_type` und `scope` aus der Token-Antwort. Zwischenablage (Cookies,
Login-Antwort, Token-Antwort) liegt unter `OIDC_WORK_DIR` (Default
`.tmp/oidc-pkce-login`) und ist durch `.gitignore` nicht versioniert.

Fehlende Pflichtvariablen brechen mit Exit 1 und einer klaren Meldung ab.

## Hinweis

Dies ist ein **manuelles Abnahmeartefakt**, kein automatisierter Test. Es
liegt bewusst unter `tests/acceptance/auth/` ohne `.robot`-Endung und wird
vom Default-Robot-Lauf (`robot tests/acceptance`) **nicht** eingesammelt. Es
braucht einen laufenden Stack und gültige Zugangsdaten.

`solve_pow.mjs` enthält Rauthys Original-WASM komprimiert und Base-64-kodiert;
es braucht nur `node` und keine weitere Datei.
