*** Settings ***
Documentation     Abnahmetests der WebUI mit der Browser Library (Playwright).
...
...               Voraussetzung: der Stack läuft (siehe README.md) und die
...               Seite ist unter ${BASE_URL} erreichbar. Der Browser wird
...               einmal pro Suite gestartet und nach der Suite geschlossen.
Resource          resources/common.resource
Library           Browser

Suite Setup       Open Calculator Page
Suite Teardown    Close Browser


*** Test Cases ***
Addition 2 + 3 zeigt das Ergebnis 5
    [Tags]    webui    calculation
    Go To    ${BASE_URL}
    Fill Text    id=operand-left    2
    Fill Text    id=operand-right    3
    Click    id=submit
    Wait Until Keyword Succeeds    15x    0.5s
    ...    Get Text    id=readout-value    ==    5

Sprachumschalter wechselt von EN nach DE
    [Tags]    webui    language
    Go To    ${BASE_URL}
    Click    css=[data-lang="en"]
    Get Text    id=submit-label    ==    Calculate
    Click    css=[data-lang="de"]
    Get Text    id=submit-label    ==    Berechnen

Anonymer Zugriff zeigt den Anmelden-Link
    [Tags]    webui    auth
    Go To    ${BASE_URL}
    Wait For Elements State    id=sign-in    visible
    Get Attribute    id=sign-in    href    ==    /auth/login
    Get Attribute    id=account    data-state    ==    anonymous

Login-Bereich ist zweisprachig
    [Tags]    webui    auth    language
    Go To    ${BASE_URL}
    Click    css=[data-lang="en"]
    Wait For Elements State    id=sign-in    visible
    Get Text    id=sign-in    ==    Sign in
    Click    css=[data-lang="de"]
    Get Text    id=sign-in    ==    Anmelden

Division durch null zeigt eine Fehlermeldung
    [Tags]    webui    negative
    Go To    ${BASE_URL}
    Fill Text    id=operand-left    5
    Fill Text    id=operand-right    0
    Click    id=op-divide
    Click    id=submit
    Wait For Elements State    id=alert    visible
    Get Text    id=alert-code    ==    INVALID_OPERAND


*** Keywords ***
Open Calculator Page
    New Browser    ${BROWSER}    headless=True
    New Page    ${BASE_URL}
