*** Settings ***
Documentation     Abnahmetests der REST-API des verteilten Taschenrechners
...               gegen die Spezifikation docs/specs/rest.yaml.
...
...               Voraussetzung: der Stack läuft (siehe README.md) und ist
...               unter ${BASE_URL} erreichbar.
Resource          resources/common.resource
Library           RequestsLibrary
Library           Collections

Suite Setup       Create Session    calculator    ${BASE_URL}


*** Test Cases ***
Health meldet alle Abhängigkeiten als verfügbar
    [Tags]    api    health
    [Documentation]    GET /api/health liefert 200, wenn alle Dienste erreichbar sind.
    ${response}=    GET On Session    calculator    /api/health
    Should Be Equal As Integers    ${response.status_code}    200
    ${body}=    Set Variable    ${response.json()}
    ${status}=    Get From Dictionary    ${body}    status
    Should Be Equal As Strings    ${status}    ok

Addition 2 + 3 wird asynchron berechnet
    [Tags]    api    calculation
    [Documentation]    POST /api/calculate akzeptiert 2+3 mit 202 und liefert
    ...                über GET /api/results/<id> schließlich das Ergebnis 5.
    ${payload}=    Create Dictionary    operator=+    left=2    right=3
    ${accepted}=    POST On Session    calculator    /api/calculate
    ...    json=${payload}    expected_status=202
    ${calculation_id}=    Get From Dictionary    ${accepted.json()}    calculation_id
    Should Not Be Empty    ${calculation_id}
    Wait For Calculation    ${calculation_id}    5

History enthält die eben berechnete ID
    [Tags]    api    history
    [Documentation]    GET /api/history listet die soeben berechnete ID.
    ${payload}=    Create Dictionary    operator=+    left=7    right=8
    ${accepted}=    POST On Session    calculator    /api/calculate
    ...    json=${payload}    expected_status=202
    ${calculation_id}=    Get From Dictionary    ${accepted.json()}    calculation_id
    Wait For Calculation    ${calculation_id}    15

    ${history}=    GET On Session    calculator    /api/history
    Should Be Equal As Integers    ${history.status_code}    200
    ${entries}=    Set Variable    ${history.json()}
    ${ids}=    Evaluate    [entry['calculation_id'] for entry in $entries]
    Should Contain    ${ids}    ${calculation_id}

Unbekannter Operator wird mit 400 abgelehnt
    [Tags]    api    negative
    [Documentation]    Ein Operator außerhalb von +, -, *, / liefert 400 mit INVALID_OPERATOR.
    ${payload}=    Create Dictionary    operator=%    left=2    right=3
    ${response}=    POST On Session    calculator    /api/calculate
    ...    json=${payload}    expected_status=400
    ${code}=    Get From Dictionary    ${response.json()}    code
    Should Be Equal As Strings    ${code}    INVALID_OPERATOR

Leerer Operand wird mit 400 abgelehnt
    [Tags]    api    negative
    [Documentation]    Ein leerer Operand liefert 400 mit INVALID_OPERAND.
    ${payload}=    Create Dictionary    operator=+    left=${EMPTY}    right=3
    ${response}=    POST On Session    calculator    /api/calculate
    ...    json=${payload}    expected_status=400
    ${code}=    Get From Dictionary    ${response.json()}    code
    Should Be Equal As Strings    ${code}    INVALID_OPERAND


*** Keywords ***
Wait For Calculation
    [Documentation]    Pollt GET /api/results/<id> bis Status done und prüft
    ...                das erwartete Ergebnis. Scheitert nach ${POLL_TIMEOUT} s.
    [Arguments]    ${calculation_id}    ${expected}
    ${deadline}=    Evaluate    time.time() + ${POLL_TIMEOUT}    modules=time
    WHILE    True
        ${response}=    GET On Session    calculator    /api/results/${calculation_id}
        Should Be Equal As Integers    ${response.status_code}    200
        ${body}=    Set Variable    ${response.json()}
        ${status}=    Get From Dictionary    ${body}    status
        IF    '${status}' == 'done'
            ${result}=    Get From Dictionary    ${body}    result
            Should Be Equal As Strings    ${result}    ${expected}
            RETURN
        END
        ${now}=    Evaluate    time.time()    modules=time
        IF    ${now} > ${deadline}
            Fail    Kein Ergebnis innerhalb von ${POLL_TIMEOUT} s: ${body}
        END
        Sleep    ${POLL_INTERVAL}
    END
