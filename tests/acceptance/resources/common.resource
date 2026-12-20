*** Settings ***
Documentation     Gemeinsame Variablen der Abnahmetests.


*** Variables ***
# Basis-URL des WebUI; per `--variable BASE_URL:...` übersteuerbar.
${BASE_URL}         http://localhost:8080
# Browser für die WebUI-Suite; per `--variable BROWSER:firefox` übersteuerbar.
${BROWSER}          chromium

# Polling der asynchronen Berechnung: 500 ms Abstand, 10 s Zeitlimit.
${POLL_INTERVAL}    0.5
${POLL_TIMEOUT}     10
