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

## Struktur

- `api.robot` – REST-Abnahme mit `RequestsLibrary`
- `webui.robot` – Browser-Abnahme mit der Browser Library (Playwright)
- `resources/common.resource` – gemeinsame Variablen
- `../../config/robot/pyproject.toml` – gepinnte Abhängigkeiten für `uv`
