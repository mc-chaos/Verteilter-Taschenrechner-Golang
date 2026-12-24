*** Settings ***
Documentation     Abnahmetests der Anmeldung, Abmeldung und der getrennten
...               Historie je Nutzer über Rauthy (OIDC PKCE) in der WebUI.
...
...               Voraussetzung: der Stack läuft und die WebUI ist unter
...               ${BASE_URL} über HTTPS erreichbar (selbstsigniertes
...               Zertifikat, wird ignoriert). Der Browser wird einmal pro
...               Suite gestartet; jeder Test bekommt einen eigenen Kontext
...               ohne Cookies, damit kein Login aus dem vorigen Test gilt.
...
...               Zugangsdaten kommen ausschließlich aus der Umgebung:
...               AUTH_USER, AUTH_ADMIN (nur Benutzernamen, Defaults),
...               RAUTHY_USER_PASSWORD, RAUTHY_ADMIN_PASSWORD (Pflicht).
...               Fehlt eine Passwort-Variable, bricht der Test mit einer
...               klaren Meldung ab.
...
...               Optional: BROWSER_EXECUTABLE (Pfad zu einem Chromium,
...               wenn Playwright keinen eigenen Browser installiert hat).
Resource          ../resources/common.resource
Library           Browser
Library           Collections
Library           RequestsLibrary

Suite Setup       Start Browser
Suite Teardown    Close Browser
Test Setup        Start Isolated Session
Test Teardown     End Session


*** Variables ***
# Login-Konten: nur Benutzernamen haben Defaults, nie ein Passwort.
${AUTH_USER}            %{AUTH_USER=user@localhost}
${AUTH_ADMIN}           %{AUTH_ADMIN=admin@localhost}
${AUTH_USER_PASSWORD}   %{RAUTHY_USER_PASSWORD=}
${AUTH_ADMIN_PASSWORD}  %{RAUTHY_ADMIN_PASSWORD=}
# Optionaler Chromium-Pfad, falls Playwright keinen eigenen Browser hat.
${BROWSER_EXECUTABLE}    %{BROWSER_EXECUTABLE=}
# Zeitfenster für Login-Callback, Abmeldung und Historien-Laden.
${LOGIN_TIMEOUT}        20s
${CALLBACK_TIMEOUT}     60s
${LOGOUT_TIMEOUT}       30s
${RESULT_TIMEOUT}       30s


*** Test Cases ***
Login funktioniert
    [Documentation]    Meldet einen Nutzer an und prüft, dass der Rechner
    ...                sichtbar und der Kontoname angezeigt wird.
    [Tags]    auth    webui    login
    ${name}=    Sign In As    ${AUTH_USER}    ${AUTH_USER_PASSWORD}
    Wait For Elements State    id=calculator    visible    timeout=${CALLBACK_TIMEOUT}
    Wait For Elements State    id=account-name    visible    timeout=${CALLBACK_TIMEOUT}
    Should Not Be Empty    ${name}
    ${state}=    Get Attribute    id=account    data-state
    Should Be Equal    ${state}    signed-in

Sperre ohne Login
    [Documentation]    Ohne Anmeldung ist nur das Login-Gate da, der Rechner
    ...                nicht bedienbar und die Rechen-API ohne Session 401.
    [Tags]    auth    webui    gate
    Go To    ${BASE_URL}
    Wait For Elements State    id=login-gate    visible    timeout=${LOGIN_TIMEOUT}
    Wait For Elements State    id=app-main    hidden    timeout=${LOGIN_TIMEOUT}
    Wait For Elements State    id=calculator    hidden    timeout=${LOGIN_TIMEOUT}
    Wait For Elements State    id=operand-left    hidden    timeout=${LOGIN_TIMEOUT}
    ${state}=    Get Attribute    id=account    data-state
    Should Be Equal    ${state}    anonymous

    ${session}=    GET On Session    api    /api/session    expected_status=401
    Should Contain    ${session.text}    UNAUTHENTICATED
    ${history}=    GET On Session    api    /api/history    expected_status=401
    Should Contain    ${history.text}    UNAUTHENTICATED
    ${payload}=    Create Dictionary    operator=+    left=1    right=2
    ${calculation}=    POST On Session    api    /api/calculate    json=${payload}    expected_status=401
    Should Contain    ${calculation.text}    UNAUTHENTICATED

Logout funktioniert
    [Documentation]    Nach der Abmeldung erscheint wieder das Login-Gate und
    ...                der Browser hat keine gültige Session mehr.
    [Tags]    auth    webui    logout
    Sign In As    ${AUTH_USER}    ${AUTH_USER_PASSWORD}
    Sign Out
    Wait For Elements State    id=login-gate    visible    timeout=${LOGOUT_TIMEOUT}
    ${state}=    Get Attribute    id=account    data-state
    Should Be Equal    ${state}    anonymous

    # Der Browser selbst (mit seinen Cookies) fragt die Session ab: 401 heißt,
    # das Session-Cookie ist wirklich weg und nicht nur die Anzeige.
    Go To    ${BASE_URL}/api/session
    ${body}=    Get Text    body
    Should Contain    ${body}    UNAUTHENTICATED

Userwechsel
    [Documentation]    Nach dem Abmelden meldet sich der nächste Nutzer an;
    ...                die angezeigte Identität wechselt, statt still als der
    ...                alte Nutzer eingeloggt zu bleiben.
    [Tags]    auth    webui    switch
    ${user_name}=    Sign In As    ${AUTH_USER}    ${AUTH_USER_PASSWORD}
    ${user_role}=    Get Text    id=account-role
    Sign Out

    # Sign In As verlangt das Login-Formular: Ein automatischer Re-Login
    # über die alte Rauthy-Session würde hier mit Timeout scheitern.
    ${admin_name}=    Sign In As    ${AUTH_ADMIN}    ${AUTH_ADMIN_PASSWORD}
    ${admin_role}=    Get Text    id=account-role
    Should Not Be Equal    ${user_name}    ${admin_name}
    Should Not Be Equal    ${user_role}    ${admin_role}
    Should Contain    ${admin_role}    ADMIN

Getrennte History je Nutzer
    [Documentation]    Zwei Nutzer rechnen mit eindeutigen, zeitstempel-
    ...                basierten Ausdrücken; jede Historie zeigt nur die
    ...                eigenen Einträge, keine Vermischung.
    [Tags]    auth    webui    history
    ${unique}=    Evaluate    int(time.time() * 1000)    modules=time
    ${user_left}=    Set Variable    11${unique}
    ${admin_left}=    Set Variable    22${unique}
    ${user_right}=    Set Variable    7
    ${admin_right}=    Set Variable    9
    ${user_expression}=    Set Variable    ${user_left} + ${user_right}
    ${admin_expression}=    Set Variable    ${admin_left} + ${admin_right}
    ${user_sum}=    Evaluate    ${user_left} + ${user_right}
    ${admin_sum}=    Evaluate    ${admin_left} + ${admin_right}

    Sign In As    ${AUTH_USER}    ${AUTH_USER_PASSWORD}
    Calculate    ${user_left}    +    ${user_right}    ${user_sum}
    Wait Until Keyword Succeeds    15s    0.5s    History Contains    ${user_expression}
    Sign Out

    Sign In As    ${AUTH_ADMIN}    ${AUTH_ADMIN_PASSWORD}
    Calculate    ${admin_left}    +    ${admin_right}    ${admin_sum}
    Wait Until Keyword Succeeds    15s    0.5s    History Contains    ${admin_expression}
    History Does Not Contain    ${user_expression}
    Sign Out

    Sign In As    ${AUTH_USER}    ${AUTH_USER_PASSWORD}
    Wait Until Keyword Succeeds    15s    0.5s    History Contains    ${user_expression}
    History Does Not Contain    ${admin_expression}


*** Keywords ***
Start Browser
    ${options}=    Create Dictionary    headless=${True}
    IF    '${BROWSER_EXECUTABLE}' != ''
        Set To Dictionary    ${options}    executablePath=${BROWSER_EXECUTABLE}
    END
    New Browser    ${BROWSER}    &{options}

Start Isolated Session
    # Frischer Kontext ohne Cookies: kein Login aus dem vorigen Test gilt.
    New Context    ignoreHTTPSErrors=${True}
    New Page    ${BASE_URL}
    # Anonyme API-Session für die Sperr-Tests (ohne Session-Cookie).
    Create Session    api    ${BASE_URL}    verify=${False}

End Session
    Run Keyword And Ignore Error    Delete All Sessions
    Close Context

Sign In As
    [Arguments]    ${email}    ${password}
    Require Credential    ${password}    RAUTHY_USER_PASSWORD oder RAUTHY_ADMIN_PASSWORD
    Go To    ${BASE_URL}/auth/login
    Wait For Elements State    css=input[name="email"]    visible    timeout=${LOGIN_TIMEOUT}
    Type Text    css=input[name="email"]    ${email}
    Press Keys    css=input[name="email"]    Tab
    Click    css=button[name="Login"][type="submit"]
    Wait For Elements State    css=input[name="password"]:not([hidden])    visible    timeout=${LOGIN_TIMEOUT}
    Type Text    css=input[name="password"]:not([hidden])    ${password}
    Click    css=button[name="Login"][type="submit"]
    Wait For Elements State    id=calculator    visible    timeout=${CALLBACK_TIMEOUT}
    Wait For Elements State    css=#account[data-state="signed-in"]    visible    timeout=${CALLBACK_TIMEOUT}
    ${name}=    Get Text    id=account-name
    RETURN    ${name}

Sign Out
    Click    id=sign-out
    Wait For Elements State    id=login-gate    visible    timeout=${LOGOUT_TIMEOUT}
    Wait For Elements State    css=#account[data-state="anonymous"]    visible    timeout=${LOGOUT_TIMEOUT}

Calculate
    [Arguments]    ${left}    ${operator}    ${right}    ${expected}
    Fill Text    id=operand-left    ${left}
    Fill Text    id=operand-right    ${right}
    Click    id=op-add
    Click    id=submit
    Wait For Elements State    css=#readout[data-kind="done"]    visible    timeout=${RESULT_TIMEOUT}
    ${value}=    Get Text    id=readout-value
    Should Be Equal As Strings    ${value}    ${expected}

History Contains
    [Arguments]    ${expression}
    Set Strict Mode    False
    ${texts}=    Get Text    css=#log-list .log__expression
    Set Strict Mode    True
    Should Contain    ${texts}    ${expression}

History Does Not Contain
    [Arguments]    ${expression}
    Set Strict Mode    False
    ${texts}=    Get Text    css=#log-list .log__expression
    Set Strict Mode    True
    Should Not Contain    ${texts}    ${expression}

Require Credential
    [Arguments]    ${value}    ${name}
    IF    '${value}' == ''
        Fail    ${name} ist nicht gesetzt. Zugangsdaten nur über Umgebungsvariablen (RAUTHY_USER_PASSWORD, RAUTHY_ADMIN_PASSWORD) bereitstellen.
    END
