# Abnahmetests (Robot Framework)

Robot-Framework-Abnahmetests des verteilten Taschenrechners. Sie laufen gegen
den kompletten Stack und prüfen die REST-API (`api.robot`) sowie die WebUI
(`webui.robot`) aus Sicht der Nutzerin.

Das Robot-Tooling liegt in `config/robot/` (`pyproject.toml`, `uv.lock`);
die Suiten bleiben hier unter `tests/acceptance/`.

## Stack starten

Die Tests brauchen den laufenden Stack aus `podman-compose.yml` im
Projektwurzelverzeichnis:

```bash
cp config/env.example env-file    # einmalig, Werte anpassen
podman-compose up -d
```

Compose liest die Laufzeitwerte aus der lokalen Umgebungsdatei im
Projektwurzelverzeichnis (Vorlage: `config/env.example`). Das WebUI ist
danach nur auf der Loopback-Adresse erreichbar: `http://localhost:8080`.

## Installation (projektlokal)

Alle Befehle werden im Projektwurzelverzeichnis ausgeführt. Die
Abhängigkeiten aus `config/robot/pyproject.toml` landen in der lokalen
virtuellen Umgebung `config/robot/.venv` – keine globalen Installationen:

```bash
uv sync --project config/robot
```

Für die WebUI-Suite muss Playwright einmalig seinen Browser herunterladen
(nur nötig, wenn Chromium noch nicht vorhanden ist):

```bash
uv run --project config/robot rfbrowser init chromium
```

Der Download ist groß (mehrere hundert Megabyte). Ohne ihn schlägt nur die
WebUI-Suite fehl; `api.robot` läuft unabhängig davon.

## Ausführen

Im Projektwurzelverzeichnis:

```bash
uv run --project config/robot robot -d .tmp/robot tests/acceptance
uv run --project config/robot robot -d .tmp/robot-api tests/acceptance/api.robot
uv run --project config/robot robot -d .tmp/robot-webui tests/acceptance/webui.robot
```

Die Ausgaben (`log.html`, `report.html`, `output.xml`) landen unter `.tmp/`
und sind durch die `.gitignore` des Projekts ignoriert.

## Variablen

| Variable | Default | Bedeutung |
| --- | --- | --- |
| `BASE_URL` | `http://localhost:8080` | Basis-URL des WebUI |
| `BROWSER` | `chromium` | Browser der WebUI-Suite |

Übersteuern per Kommandozeile:

```bash
uv run --project config/robot robot -d .tmp/robot \
    --variable BASE_URL:http://localhost:9090 tests/acceptance
uv run --project config/robot robot -d .tmp/robot-webui \
    --variable BROWSER:firefox tests/acceptance/webui.robot
```

## Retention

`retention.robot` prüft den Prune des `history-worker`: Es legt zwölf
Berechnungen an und wartet, bis `GET /api/history` nur noch die neuesten
`HISTORY_KEEP` Einträge enthält, neueste zuerst.

Voraussetzung ist eine kleine Prüfperiode und ein `HISTORY_KEEP` **kleiner
als 10** – das API-Limit von `GET /api/history`; sonst wäre ein ausgefallener
Prune unsichtbar und die Suite überspringt sich. In der lokalen
Umgebungsdatei des Stacks (`.env`, Vorlage: `config/env.example`) setzen:

```bash
HISTORY_INTERVAL=2s
HISTORY_KEEP=5
```

Danach den Stack neu starten und die Werte auch in der Shell einlesen (die
Suite liest `HISTORY_KEEP` aus der Umgebung des Robot-Prozesses):

```bash
set -a; . ./.env; set +a
podman-compose up -d
uv run --project config/robot robot -d .tmp/retention tests/acceptance/retention.robot
```

## Degradierte Fälle (Timeout und Überlast)

`degraded.robot` prüft die beiden Fehlerbilder der WebUI: die Timeout-Meldung
nach dem Wartefenster und den Überlast-Hinweis bei `503 OVERLOADED`. Beide
Fälle laufen nur mit passend konfiguriertem Stack; sonst überspringt
(`Skip If`) sie die Suite.

Die Werte stehen in der lokalen Umgebungsdatei des Stacks (`.env` im
Projektwurzelverzeichnis, Vorlage: `config/env.example`):

```bash
RESULT_WAIT=0s                    # Timeout-Fall: kurzes Wartefenster
FRONTEND_RESULT_STREAM=no-results  # Timeout-Fall: nur das Frontend liest einen Stream ohne Ergebnisse
BACKEND_MAX_CONCURRENT=0          # Überlast-Fall: keine freie Kapazität
```

Der Timeout tritt deterministisch nur auf, wenn `RESULT_WAIT=0s` **und**
`FRONTEND_RESULT_STREAM=no-results` gesetzt sind: Das Frontend liest dann einen
Stream, in den das Backend nicht schreibt. Bewusst nicht `RESULT_STREAM` – das
leitet auch den result-worker um und macht den Fall unprüfbar. Ein leeres
`FRONTEND_RESULT_STREAM` bedeutet Normalbetrieb (das Frontend nutzt den Stream
aus `RESULT_STREAM`).

Danach den Stack neu starten. Die Skip-Prüfung liest die Umgebung des
Robot-Prozesses, deshalb die Datei vorher auch in der Shell einlesen:

```bash
set -a; . ./.env; set +a
podman-compose up -d
uv run --project config/robot robot --include degraded tests/acceptance/degraded.robot
# oder: scripts/acceptance.sh --degraded
```

Ohne `RESULT_WAIT=0s|0` bzw. `BACKEND_MAX_CONCURRENT=0` werden beide Fälle
übersprungen.

## Struktur

- `api.robot` – REST-Abnahme mit `RequestsLibrary`
- `webui.robot` – Browser-Abnahme mit der Browser Library (Playwright)
- `degraded.robot` – Timeout- und Überlast-Fälle der WebUI (`--include degraded`)
- `retention.robot` – Prune der Historie durch den `history-worker`
- `resources/common.resource` – gemeinsame Variablen
- `../../config/robot/pyproject.toml` – gepinnte Abhängigkeiten für `uv`
