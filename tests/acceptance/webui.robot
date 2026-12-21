*** Settings ***
Documentation     Abnahmetests der WebUI mit der Browser Library (Playwright).
...
...               Voraussetzung: der Stack läuft (siehe README.md) und die
...               Seite ist unter ${BASE_URL} erreichbar. Der Browser wird
...               einmal pro Suite gestartet und nach der Suite geschlossen.
...
...               Seit dem Login-Gate (TASK-17) ist der Rechner nur für
...               angemeldete Nutzer sichtbar. Anonyme Tests prüfen das Gate;
...               Tests am Rechner selbst brauchen eine Session und werden
...               übersprungen, weil ein automatisierter Login nicht sauber
...               möglich ist (siehe Begründung an den Skip-Tests und
...               auth/README.md für den manuellen Nachweis).
Resource          resources/common.resource
Library           Browser
Library           String

Suite Setup       Open Calculator Page
Suite Teardown    Close Browser


*** Test Cases ***
Anonymer Zugriff zeigt das Login-Gate
    [Tags]    webui    auth
    Go To    ${BASE_URL}
    Wait For Elements State    id=login-gate    visible
    Wait For Elements State    id=calculator    hidden
    Wait For Elements State    id=app-main    hidden
    Get Attribute    id=account    data-state    ==    anonymous
    Get Attribute    id=sign-in    href    ==    /auth/login
    Get Attribute    id=gate-sign-in    href    ==    /auth/login

Login-Gate ist zweisprachig
    [Tags]    webui    auth    language
    Go To    ${BASE_URL}
    Wait For Elements State    id=login-gate    visible
    Click    css=[data-lang="en"]
    Gate Text Is    id=login-title    sign in to calculate
    Gate Text Is    css=#login-gate .gate__text    the calculator is only available to signed-in users. sign in with your account to calculate and keep your results.
    Gate Text Is    id=gate-sign-in    sign in
    Click    css=[data-lang="de"]
    Gate Text Is    id=login-title    zum rechnen anmelden
    Gate Text Is    css=#login-gate .gate__text    der rechner steht nur angemeldeten nutzern zur verfügung. melden sie sich mit ihrem konto an, um zu rechnen und ihre ergebnisse zu speichern.
    Gate Text Is    id=gate-sign-in    anmelden

Addition 2 + 3 zeigt das Ergebnis 5
    [Tags]    webui    calculation
    Skip    Login-Pflicht: Ein automatisierter Login bräuchte den vollen OIDC-Authorization-Code-Flow mit PKCE gegen Rauthy inklusive Proof-of-Work (WASM, node), CSRF-Token und echten Zugangsdaten. Einen Session-Helper oder eine Test-Injektion gibt es nicht; Auth-Abschalten per Env würde das Gate abschwächen und ist unzulässig. Manueller Nachweis: tests/acceptance/auth/README.md.

Sprachumschalter wechselt von EN nach DE
    [Tags]    webui    language
    Skip    Login-Pflicht: Der Sprachumschalter am Rechner (submit-label) ist nur angemeldet erreichbar; ein automatisierter Login ist nicht sauber möglich (OIDC-PKCE, PoW, CSRF, Zugangsdaten). Das Gate selbst wird anonym in "Login-Gate ist zweisprachig" geprüft. Manueller Nachweis: tests/acceptance/auth/README.md.

Division durch null zeigt eine Fehlermeldung
    [Tags]    webui    negative
    Skip    Login-Pflicht: Der Rechner ist nur angemeldet erreichbar; ein automatisierter Login ist nicht sauber möglich (OIDC-PKCE, PoW, CSRF, Zugangsdaten). Manueller Nachweis: tests/acceptance/auth/README.md.


*** Keywords ***
Open Calculator Page
    New Browser    ${BROWSER}    headless=True
    New Page    ${BASE_URL}

Gate Text Is
    [Arguments]    ${selector}    ${expected}
    ${text}=    Get Text    ${selector}
    ${text}=    Convert To Lower Case    ${text}
    Should Be Equal    ${text}    ${expected}
